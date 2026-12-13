/*
 Copyright (c) 2021, 2022 Oracle and/or its affiliates.

 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at

      https://www.apache.org/licenses/LICENSE-2.0

 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
 limitations under the License.
*/

package scope

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-logr/logr"
	infrastructurev1beta3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil/ptr"
	identityClient "github.com/oracle/cluster-api-provider-oci/cloud/services/identity"
	lb "github.com/oracle/cluster-api-provider-oci/cloud/services/loadbalancer"
	nlb "github.com/oracle/cluster-api-provider-oci/cloud/services/networkloadbalancer"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/vcn"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/identity"
	"github.com/pkg/errors"
	"k8s.io/klog/v2/klogr"
	k8sptr "k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	AvailabilityDomain                = "AvailabilityDomain"
	FaultDomain                       = "FaultDomain"
	OCIClusterKind                    = "OCICluster"
	OCIManagedClusterKind             = "OCIManagedCluster"
	OCIManagedClusterControlPlaneKind = "OCIManagedClusterControlPlane"
)

// ClusterScopeParams defines the params need to create a new ClusterScope
type ClusterScopeParams struct {
	Client                    client.Client
	Logger                    *logr.Logger
	Cluster                   *clusterv1.Cluster
	VCNClient                 vcn.Client
	NetworkLoadBalancerClient nlb.NetworkLoadBalancerClient
	LoadBalancerClient        lb.LoadBalancerClient
	IdentityClient            identityClient.Client
	// RegionIdentifier Identifier as specified here https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm
	RegionIdentifier      string
	OCIAuthConfigProvider common.ConfigurationProvider
	ClientProvider        *ClientProvider
	OCIClusterAccessor    OCIClusterAccessor
	// RegionIdentifier Key as specified here https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm
	RegionKey string
}

type ClusterScope struct {
	*logr.Logger
	client                    client.Client
	patchHelper               *patch.Helper
	Cluster                   *clusterv1.Cluster
	VCNClient                 vcn.Client
	NetworkLoadBalancerClient nlb.NetworkLoadBalancerClient
	LoadBalancerClient        lb.LoadBalancerClient
	IdentityClient            identityClient.Client
	// RegionIdentifier Identifier as specified here https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm
	RegionIdentifier   string
	ClientProvider     *ClientProvider
	OCIClusterAccessor OCIClusterAccessor
	// RegionIdentifier Key as specified here https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm
	RegionKey string
}

// NewClusterScope creates a ClusterScope given the ClusterScopeParams
func NewClusterScope(params ClusterScopeParams) (*ClusterScope, error) {
	// TODO add conditions everywhere properly and events as well
	if params.Cluster == nil {
		return nil, errors.New("failed to generate new scope from nil Cluster")
	}
	if params.OCIClusterAccessor == nil {
		return nil, errors.New("failed to generate new scope from nil OCIClusterAccessor")
	}

	if params.Logger == nil {
		log := klogr.New()
		params.Logger = &log
	}

	return &ClusterScope{
		Logger:                    params.Logger,
		client:                    params.Client,
		Cluster:                   params.Cluster,
		VCNClient:                 params.VCNClient,
		NetworkLoadBalancerClient: params.NetworkLoadBalancerClient,
		LoadBalancerClient:        params.LoadBalancerClient,
		IdentityClient:            params.IdentityClient,
		RegionIdentifier:          params.RegionIdentifier,
		ClientProvider:            params.ClientProvider,
		OCIClusterAccessor:        params.OCIClusterAccessor,
		RegionKey:                 params.RegionKey,
	}, nil
}

func (s *ClusterScope) IsResourceCreatedByClusterAPI(resourceFreeFormTags map[string]string) bool {
	tagsAddedByClusterAPI := ociutil.BuildClusterTags(s.OCIClusterAccessor.GetOCIResourceIdentifier())
	for k, v := range tagsAddedByClusterAPI {
		if resourceFreeFormTags[k] != v {
			return false
		}
	}
	return true
}

// RepairUnnamedFailureDomains removes invalid entries already stored by a
// legacy writer before the native patch helper writes any status.
func RepairUnnamedFailureDomains(ctx context.Context, c client.Client, cluster client.Object, domains *[]clusterv1.FailureDomain) error {
	unnamed := func(domain clusterv1.FailureDomain) bool { return domain.Name == "" }
	if !slices.ContainsFunc(*domains, unnamed) {
		return nil
	}

	before := cluster.DeepCopyObject().(client.Object)
	*domains = slices.DeleteFunc(*domains, unnamed)
	return c.Status().Patch(ctx, cluster, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

func (s *ClusterScope) ReconcileFailureDomains(ctx context.Context) error {
	if len(s.OCIClusterAccessor.GetFailureDomains()) == 0 {
		return s.setFailureDomains(ctx)
	}
	return nil
}

// setFailureDomains sets the failure domains of the environment based on whether it is single AD or multi AD regions
// in case of single AD regions, the failure domain will be fault domain, in case of multi Ad regions, it will
// be AD
func (s *ClusterScope) setFailureDomains(ctx context.Context) error {
	adMap := s.OCIClusterAccessor.GetAvailabilityDomains()
	if adMap == nil {
		reqAd := identity.ListAvailabilityDomainsRequest{CompartmentId: common.String(s.GetCompartmentId())}

		respAd, err := s.IdentityClient.ListAvailabilityDomains(ctx, reqAd)
		if err != nil {
			s.Logger.Error(err, "failed to list identity domains")
			return err
		}

		// build the AD list for cluster
		adMap, err = s.setAvailabiltyDomainSpec(ctx, respAd.Items)
		if err != nil {
			return err
		}
	}

	numOfAds := len(adMap)
	if numOfAds != 1 && numOfAds != 3 {
		err := errors.New(fmt.Sprintf("invalid number of Availability Domains, should be either 1 or 3, but got %d", numOfAds))
		s.Logger.Error(err, "invalid number of Availability Domains")
		return err
	}

	if numOfAds == 3 {
		for k := range adMap {
			adIndex := strings.LastIndexAny(k, "-")
			if adIndex < 0 {
				return errors.New(fmt.Sprintf("could not infer ad number from availability domain %s", k))
			}
			adNumber := k[adIndex+1:]
			_, err := strconv.Atoi(adNumber)
			if err != nil {
				return errors.New(fmt.Sprintf("availability domain is not a valid integer: availability domain %s", k))
			}
			s.SetFailureDomain(adNumber, clusterv1.FailureDomain{
				ControlPlane: k8sptr.To(true),
				Attributes:   map[string]string{AvailabilityDomain: k},
			})
		}
	} else {
		// only first element is used, hence break at the end
		for k := range adMap {
			for i, fd := range adMap[k].FaultDomains {
				s.SetFailureDomain(strconv.Itoa(i+1), clusterv1.FailureDomain{
					ControlPlane: k8sptr.To(true),
					Attributes: map[string]string{
						AvailabilityDomain: k,
						FaultDomain:        fd,
					},
				})
			}
			break
		}

	}

	return nil
}

// SetFailureDomain sets the cluster's failure domain in the status
func (s *ClusterScope) SetFailureDomain(id string, spec clusterv1.FailureDomain) {
	s.OCIClusterAccessor.SetFailureDomain(id, spec)
}

// setAvailabiltyDomainSpec builds the OCIAvailabilityDomain list and sets the OCICluster's spec with this list
// so that other parts of the provider have access to ADs and FDs without having to make multiple calls to identity.
func (s *ClusterScope) setAvailabiltyDomainSpec(ctx context.Context, ads []identity.AvailabilityDomain) (map[string]infrastructurev1beta3.OCIAvailabilityDomain, error) {
	clusterAds := make(map[string]infrastructurev1beta3.OCIAvailabilityDomain)
	for _, ad := range ads {
		reqFd := identity.ListFaultDomainsRequest{
			CompartmentId:      common.String(s.GetCompartmentId()),
			AvailabilityDomain: ad.Name,
		}
		respFd, err := s.IdentityClient.ListFaultDomains(ctx, reqFd)
		if err != nil {
			s.Logger.Error(err, "failed to list fault domains")
			return nil, err
		}

		var faultDomains []string
		for _, fd := range respFd.Items {
			faultDomains = append(faultDomains, *fd.Name)
		}

		adName := *ad.Name
		clusterAds[adName] = infrastructurev1beta3.OCIAvailabilityDomain{
			Name:         adName,
			FaultDomains: faultDomains,
		}
	}
	s.OCIClusterAccessor.SetAvailabilityDomains(clusterAds)

	return clusterAds, nil
}

// GetDefinedTags returns a map of DefinedTags defined in the OCICluster's spec
func (s *ClusterScope) GetDefinedTags() map[string]map[string]interface{} {
	tags := s.OCIClusterAccessor.GetDefinedTags()
	if tags == nil {
		return make(map[string]map[string]interface{})
	}
	definedTags := make(map[string]map[string]interface{})
	for ns, mapNs := range tags {
		mapValues := make(map[string]interface{})
		for k, v := range mapNs {
			mapValues[k] = v
		}
		definedTags[ns] = mapValues
	}
	return definedTags
}

// GetCompartmentId returns the CompartmentId defined in OCICluster's spec
func (s *ClusterScope) GetCompartmentId() string {
	return s.OCIClusterAccessor.GetCompartmentId()
}

// APIServerPort returns the APIServerPort to use when creating the load balancer.
func (s *ClusterScope) APIServerPort() int32 {
	if s.Cluster.Spec.ClusterNetwork.APIServerPort != 0 {
		return s.Cluster.Spec.ClusterNetwork.APIServerPort
	}
	return ApiServerPort
}

// GetFreeFormTags returns a map of FreeformTags defined in the OCICluster's spec
func (s *ClusterScope) GetFreeFormTags() map[string]string {
	tags := s.OCIClusterAccessor.GetFreeformTags()
	completeTags := make(map[string]string)
	for k, v := range tags {
		completeTags[k] = v
	}
	tagsAddedByClusterAPI := ociutil.BuildClusterTags(s.OCIClusterAccessor.GetOCIResourceIdentifier())
	for k, v := range tagsAddedByClusterAPI {
		completeTags[k] = v
	}
	return completeTags
}

func (s *ClusterScope) GetOCIClusterAccessor() OCIClusterAccessor {
	return s.OCIClusterAccessor
}

func (s *ClusterScope) getDRG() *infrastructurev1beta3.DRG {
	return s.OCIClusterAccessor.GetNetworkSpec().VCNPeering.DRG
}

func (s *ClusterScope) getDrgID() *string {
	return s.getDRG().ID
}

func (s *ClusterScope) isPeeringEnabled() bool {
	return s.OCIClusterAccessor.GetNetworkSpec().VCNPeering != nil
}

// SetRegionKey sets the region key in the scope
func (s *ClusterScope) SetRegionKey(ctx context.Context) error {
	regionCode, err := GetRegionCodeFromRegion(ctx, s.IdentityClient, s.RegionIdentifier)
	if err != nil {
		s.Logger.Error(err, "failed to get shortId for the region")
		return err
	}
	s.RegionKey = regionCode
	return nil
}

// GetRegionCodeFromRegion pulls all OCI regions available and returns the passed in region's code if contained in
// the list.
//
// example: "ca-toronto-1" -> "YYZ"
func GetRegionCodeFromRegion(ctx context.Context, identityClient identityClient.Client, region string) (string, error) {
	regionCodes, err := identityClient.ListRegions(ctx)
	if err != nil {
		return "", errors.Wrap(err, "failed to list oci regions")
	}
	for _, regionCode := range regionCodes.Items {
		if ptr.StringEquals(regionCode.Name, region) {
			return *regionCode.Key, nil
		}
	}
	return "", errors.Errorf("unable to get region code from region name")
}
