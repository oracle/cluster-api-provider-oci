//go:build integration

/*
Copyright (c) 2026 Oracle and/or its affiliates.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package integration_test

import (
	"context"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	baseservice "github.com/oracle/cluster-api-provider-oci/cloud/services/base"
	okeservice "github.com/oracle/cluster-api-provider-oci/cloud/services/containerengine"
	"github.com/oracle/oci-go-sdk/v65/common"
	oke "github.com/oracle/oci-go-sdk/v65/containerengine"
)

const integrationKubeconfig = `apiVersion: v1
kind: Config
clusters:
- name: integration
  cluster:
    certificate-authority-data: Y2E=
    server: https://10.0.0.2:6443
contexts:
- name: integration
  context:
    cluster: integration
    user: integration
current-context: integration
users:
- name: integration
  user: {}
`

type fakeBaseClient struct {
	mu sync.Mutex

	tokenCount int
}

func (f *fakeBaseClient) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenCount = 0
}

func (f *fakeBaseClient) GenerateToken(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenCount++
	return "integration-token", nil
}

func (f *fakeBaseClient) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCount
}

var _ baseservice.BaseClient = &fakeBaseClient{}

type fakeContainerEngineClient struct {
	unexpectedContainerEngineClient

	mu sync.Mutex

	clusters                    map[string]oke.Cluster
	workRequests                map[string]fakeWorkRequestResource
	createCount                 int
	updateCount                 int
	deleteCount                 int
	kubeconfigCount             int
	nodePools                   map[string]oke.NodePool
	nodePoolCreateCount         int
	nodePoolUpdateCount         int
	nodePoolDeleteCount         int
	nodePoolInspectCount        int
	virtualNodePools            map[string]oke.VirtualNodePool
	virtualNodePoolCreateCount  int
	virtualNodePoolUpdateCount  int
	virtualNodePoolDeleteCount  int
	virtualNodePoolInspectCount int
	virtualNodeListCount        int
	lastVirtualNodeListSize     int
	operationFailures           map[fakeOKEOperation]error
	operationAttempts           map[fakeOKEOperation]int
	clusterCreateState          oke.ClusterLifecycleStateEnum
	clusterUpdateState          oke.ClusterLifecycleStateEnum
	nodePoolCreateState         oke.NodePoolLifecycleStateEnum
	nodePoolUpdateState         oke.NodePoolLifecycleStateEnum
	virtualNodePoolCreateState  oke.VirtualNodePoolLifecycleStateEnum
	virtualNodePoolUpdateState  oke.VirtualNodePoolLifecycleStateEnum
}

type fakeOKEOperation string

const (
	createClusterOperation         fakeOKEOperation = "create OKE cluster"
	updateClusterOperation         fakeOKEOperation = "update OKE cluster"
	deleteClusterOperation         fakeOKEOperation = "delete OKE cluster"
	createKubeconfigOperation      fakeOKEOperation = "create OKE kubeconfig"
	getAddonOperation              fakeOKEOperation = "get OKE addon"
	createNodePoolOperation        fakeOKEOperation = "create OKE node pool"
	updateNodePoolOperation        fakeOKEOperation = "update OKE node pool"
	deleteNodePoolOperation        fakeOKEOperation = "delete OKE node pool"
	createVirtualNodePoolOperation fakeOKEOperation = "create OKE virtual node pool"
	updateVirtualNodePoolOperation fakeOKEOperation = "update OKE virtual node pool"
	deleteVirtualNodePoolOperation fakeOKEOperation = "delete OKE virtual node pool"
)

type fakeWorkRequestResource struct {
	entityType string
	id         string
}

func newFakeContainerEngineClient() *fakeContainerEngineClient {
	f := &fakeContainerEngineClient{}
	f.reset()
	return f
}

func (f *fakeContainerEngineClient) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clusters = map[string]oke.Cluster{}
	f.workRequests = map[string]fakeWorkRequestResource{}
	f.nodePools = map[string]oke.NodePool{}
	f.createCount = 0
	f.updateCount = 0
	f.deleteCount = 0
	f.kubeconfigCount = 0
	f.nodePoolCreateCount = 0
	f.nodePoolUpdateCount = 0
	f.nodePoolDeleteCount = 0
	f.nodePoolInspectCount = 0
	f.virtualNodePools = map[string]oke.VirtualNodePool{}
	f.virtualNodePoolCreateCount = 0
	f.virtualNodePoolUpdateCount = 0
	f.virtualNodePoolDeleteCount = 0
	f.virtualNodePoolInspectCount = 0
	f.virtualNodeListCount = 0
	f.lastVirtualNodeListSize = 0
	f.operationFailures = map[fakeOKEOperation]error{}
	f.operationAttempts = map[fakeOKEOperation]int{}
	f.clusterCreateState = oke.ClusterLifecycleStateActive
	f.clusterUpdateState = oke.ClusterLifecycleStateActive
	f.nodePoolCreateState = oke.NodePoolLifecycleStateActive
	f.nodePoolUpdateState = oke.NodePoolLifecycleStateActive
	f.virtualNodePoolCreateState = oke.VirtualNodePoolLifecycleStateActive
	f.virtualNodePoolUpdateState = oke.VirtualNodePoolLifecycleStateActive
}

func (f *fakeContainerEngineClient) counts() (active, creates, updates, deletes, kubeconfigs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.clusters), f.createCount, f.updateCount, f.deleteCount, f.kubeconfigCount
}

func (f *fakeContainerEngineClient) nodePoolCounts() (active, creates, updates, deletes, inspections int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.nodePools), f.nodePoolCreateCount, f.nodePoolUpdateCount, f.nodePoolDeleteCount, f.nodePoolInspectCount
}

func (f *fakeContainerEngineClient) virtualNodePoolCounts() (active, creates, updates, deletes, inspections int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.virtualNodePools), f.virtualNodePoolCreateCount, f.virtualNodePoolUpdateCount, f.virtualNodePoolDeleteCount, f.virtualNodePoolInspectCount
}

func (f *fakeContainerEngineClient) virtualNodePoolSize() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, pool := range f.virtualNodePools {
		if pool.Size != nil {
			return *pool.Size
		}
	}
	return 0
}

func (f *fakeContainerEngineClient) virtualNodePoolDebug() (size, listCalls, lastListSize int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, pool := range f.virtualNodePools {
		if pool.Size != nil {
			size = *pool.Size
		}
	}
	return size, f.virtualNodeListCount, f.lastVirtualNodeListSize
}

func (f *fakeContainerEngineClient) setFailure(operation fakeOKEOperation, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operationFailures[operation] = err
}

func (f *fakeContainerEngineClient) clearFailure(operation fakeOKEOperation) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.operationFailures, operation)
}

func (f *fakeContainerEngineClient) operationAttemptCount(operation fakeOKEOperation) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.operationAttempts[operation]
}

func (f *fakeContainerEngineClient) operationFailureLocked(operation fakeOKEOperation) error {
	f.operationAttempts[operation]++
	return f.operationFailures[operation]
}

func (f *fakeContainerEngineClient) setClusterCreateState(state oke.ClusterLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clusterCreateState = state
}

func (f *fakeContainerEngineClient) setClusterUpdateState(state oke.ClusterLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clusterUpdateState = state
}

func (f *fakeContainerEngineClient) setClusterState(id string, state oke.ClusterLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cluster, ok := f.clusters[id]
	if !ok {
		return
	}
	cluster.LifecycleState = state
	f.clusters[id] = cluster
}

func (f *fakeContainerEngineClient) seedCluster(cluster oke.Cluster) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clusters[stringValue(cluster.Id)] = cluster
}

func (f *fakeContainerEngineClient) cluster(id string) (oke.Cluster, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cluster, ok := f.clusters[id]
	return cluster, ok
}

func (f *fakeContainerEngineClient) setNodePoolCreateState(state oke.NodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodePoolCreateState = state
}

func (f *fakeContainerEngineClient) setNodePoolUpdateState(state oke.NodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodePoolUpdateState = state
}

func (f *fakeContainerEngineClient) setNodePoolState(id string, state oke.NodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.nodePools[id]
	if !ok {
		return
	}
	pool.LifecycleState = state
	f.nodePools[id] = pool
}

func (f *fakeContainerEngineClient) seedNodePool(pool oke.NodePool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pool.Nodes == nil {
		pool.Nodes = fakeNodesForPool(&pool)
	}
	f.nodePools[stringValue(pool.Id)] = pool
}

func (f *fakeContainerEngineClient) nodePool(id string) (oke.NodePool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.nodePools[id]
	return pool, ok
}

func (f *fakeContainerEngineClient) resizeNodePool(id string, size int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.nodePools[id]
	if !ok {
		return
	}
	if pool.NodeConfigDetails == nil {
		pool.NodeConfigDetails = &oke.NodePoolNodeConfigDetails{}
	}
	pool.NodeConfigDetails.Size = common.Int(size)
	pool.Nodes = fakeNodesForPool(&pool)
	f.nodePools[id] = pool
}

func (f *fakeContainerEngineClient) seedVirtualNodePool(pool oke.VirtualNodePool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePools[stringValue(pool.Id)] = pool
}

func (f *fakeContainerEngineClient) virtualNodePool(id string) (oke.VirtualNodePool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.virtualNodePools[id]
	return pool, ok
}

func (f *fakeContainerEngineClient) setVirtualNodePoolCreateState(state oke.VirtualNodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePoolCreateState = state
}

func (f *fakeContainerEngineClient) setVirtualNodePoolUpdateState(state oke.VirtualNodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePoolUpdateState = state
}

func (f *fakeContainerEngineClient) setVirtualNodePoolState(id string, state oke.VirtualNodePoolLifecycleStateEnum) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.virtualNodePools[id]
	if !ok {
		return
	}
	pool.LifecycleState = state
	f.virtualNodePools[id] = pool
}

func (f *fakeContainerEngineClient) resizeVirtualNodePool(id string, size int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pool, ok := f.virtualNodePools[id]
	if !ok {
		return
	}
	pool.Size = common.Int(size)
	f.virtualNodePools[id] = pool
}

func (f *fakeContainerEngineClient) CreateCluster(_ context.Context, request oke.CreateClusterRequest) (oke.CreateClusterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(createClusterOperation); err != nil {
		return oke.CreateClusterResponse{}, err
	}
	f.createCount++
	id := nextFakeOCID("cluster")
	workRequestID := "work-request-create-" + id
	details := request.CreateClusterDetails
	clusterType := details.Type
	if clusterType == "" {
		clusterType = oke.ClusterTypeBasicCluster
	}
	options := normalizedOKEOptions(details.Options)
	cluster := oke.Cluster{
		Id:                       common.String(id),
		Name:                     details.Name,
		CompartmentId:            details.CompartmentId,
		EndpointConfig:           &oke.ClusterEndpointConfig{SubnetId: details.EndpointConfig.SubnetId, NsgIds: append([]string(nil), details.EndpointConfig.NsgIds...)},
		VcnId:                    details.VcnId,
		KubernetesVersion:        details.KubernetesVersion,
		KmsKeyId:                 details.KmsKeyId,
		FreeformTags:             cloneStringMap(details.FreeformTags),
		DefinedTags:              cloneDefinedTags(details.DefinedTags),
		Options:                  options,
		LifecycleState:           f.clusterCreateState,
		Endpoints:                &oke.ClusterEndpoints{PublicEndpoint: common.String("198.51.100.10"), PrivateEndpoint: common.String("10.0.0.2:6443")},
		ImagePolicyConfig:        &oke.ImagePolicyConfig{IsPolicyEnabled: common.Bool(false), KeyDetails: []oke.KeyDetails{}},
		ClusterPodNetworkOptions: append([]oke.ClusterPodNetworkOptionDetails(nil), details.ClusterPodNetworkOptions...),
		Type:                     clusterType,
	}
	f.clusters[id] = cluster
	f.workRequests[workRequestID] = fakeWorkRequestResource{entityType: "cluster", id: id}
	return oke.CreateClusterResponse{
		OpcWorkRequestId: common.String(workRequestID),
		OpcRequestId:     common.String("request-create-" + id),
	}, nil
}

func (f *fakeContainerEngineClient) GetWorkRequest(_ context.Context, request oke.GetWorkRequestRequest) (oke.GetWorkRequestResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	resource, ok := f.workRequests[stringValue(request.WorkRequestId)]
	if !ok {
		return oke.GetWorkRequestResponse{}, ociutil.ErrNotFound
	}
	return oke.GetWorkRequestResponse{
		WorkRequest: oke.WorkRequest{
			Id: request.WorkRequestId,
			Resources: []oke.WorkRequestResource{{
				EntityType: common.String(resource.entityType),
				Identifier: common.String(resource.id),
			}},
		},
		OpcRequestId: common.String("request-work-" + resource.id),
	}, nil
}

func (f *fakeContainerEngineClient) GetCluster(_ context.Context, request oke.GetClusterRequest) (oke.GetClusterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cluster, ok := f.clusters[stringValue(request.ClusterId)]
	if !ok {
		return oke.GetClusterResponse{}, ociutil.ErrNotFound
	}
	return oke.GetClusterResponse{Cluster: cluster}, nil
}

func (f *fakeContainerEngineClient) ListClusters(_ context.Context, request oke.ListClustersRequest) (oke.ListClustersResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := make([]oke.ClusterSummary, 0, len(f.clusters))
	for _, cluster := range f.clusters {
		if request.Name != nil && stringValue(cluster.Name) != stringValue(request.Name) {
			continue
		}
		items = append(items, oke.ClusterSummary{
			Id:                       cluster.Id,
			Name:                     cluster.Name,
			CompartmentId:            cluster.CompartmentId,
			EndpointConfig:           cluster.EndpointConfig,
			VcnId:                    cluster.VcnId,
			KubernetesVersion:        cluster.KubernetesVersion,
			FreeformTags:             cloneStringMap(cluster.FreeformTags),
			DefinedTags:              cloneDefinedTags(cluster.DefinedTags),
			Options:                  cluster.Options,
			LifecycleState:           cluster.LifecycleState,
			Endpoints:                cluster.Endpoints,
			ImagePolicyConfig:        cluster.ImagePolicyConfig,
			ClusterPodNetworkOptions: append([]oke.ClusterPodNetworkOptionDetails(nil), cluster.ClusterPodNetworkOptions...),
			Type:                     cluster.Type,
		})
	}
	return oke.ListClustersResponse{Items: items}, nil
}

func (f *fakeContainerEngineClient) UpdateCluster(_ context.Context, request oke.UpdateClusterRequest) (oke.UpdateClusterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(updateClusterOperation); err != nil {
		return oke.UpdateClusterResponse{}, err
	}
	id := stringValue(request.ClusterId)
	cluster, ok := f.clusters[id]
	if !ok {
		return oke.UpdateClusterResponse{}, ociutil.ErrNotFound
	}
	f.updateCount++
	details := request.UpdateClusterDetails
	cluster.Name = details.Name
	cluster.KubernetesVersion = details.KubernetesVersion
	cluster.FreeformTags = cloneStringMap(details.FreeformTags)
	cluster.DefinedTags = cloneDefinedTags(details.DefinedTags)
	cluster.LifecycleState = f.clusterUpdateState
	f.clusters[id] = cluster
	return oke.UpdateClusterResponse{}, nil
}

func (f *fakeContainerEngineClient) DeleteCluster(_ context.Context, request oke.DeleteClusterRequest) (oke.DeleteClusterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(deleteClusterOperation); err != nil {
		return oke.DeleteClusterResponse{}, err
	}
	id := stringValue(request.ClusterId)
	if _, ok := f.clusters[id]; !ok {
		return oke.DeleteClusterResponse{}, ociutil.ErrNotFound
	}
	delete(f.clusters, id)
	f.deleteCount++
	return oke.DeleteClusterResponse{OpcWorkRequestId: common.String("work-request-delete-" + id)}, nil
}

func (f *fakeContainerEngineClient) CreateKubeconfig(context.Context, oke.CreateKubeconfigRequest) (oke.CreateKubeconfigResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(createKubeconfigOperation); err != nil {
		return oke.CreateKubeconfigResponse{}, err
	}
	f.kubeconfigCount++
	return oke.CreateKubeconfigResponse{
		Content:      io.NopCloser(strings.NewReader(integrationKubeconfig)),
		OpcRequestId: common.String("request-kubeconfig"),
	}, nil
}

func (f *fakeContainerEngineClient) GetAddon(ctx context.Context, request oke.GetAddonRequest) (oke.GetAddonResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(getAddonOperation); err != nil {
		return oke.GetAddonResponse{}, err
	}
	return f.unexpectedContainerEngineClient.GetAddon(ctx, request)
}

func (f *fakeContainerEngineClient) CreateNodePool(_ context.Context, request oke.CreateNodePoolRequest) (oke.CreateNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(createNodePoolOperation); err != nil {
		return oke.CreateNodePoolResponse{}, err
	}
	f.nodePoolCreateCount++
	id := nextFakeOCID("nodepool")
	workRequestID := "work-request-create-" + id
	details := request.CreateNodePoolDetails
	nodeConfig := normalizeNodePoolConfig(details.NodeConfigDetails)
	nodePool := oke.NodePool{
		Id:                           common.String(id),
		LifecycleState:               f.nodePoolCreateState,
		CompartmentId:                details.CompartmentId,
		ClusterId:                    details.ClusterId,
		Name:                         details.Name,
		KubernetesVersion:            details.KubernetesVersion,
		NodeMetadata:                 cloneStringMap(details.NodeMetadata),
		NodeShapeConfig:              normalizeNodeShapeConfig(details.NodeShapeConfig),
		NodeSourceDetails:            normalizeNodeSource(details.NodeSourceDetails),
		NodeShape:                    details.NodeShape,
		InitialNodeLabels:            append([]oke.KeyValue(nil), details.InitialNodeLabels...),
		SshPublicKey:                 details.SshPublicKey,
		NodeConfigDetails:            nodeConfig,
		FreeformTags:                 cloneStringMap(details.FreeformTags),
		DefinedTags:                  cloneDefinedTags(details.DefinedTags),
		NodeEvictionNodePoolSettings: details.NodeEvictionNodePoolSettings,
		NodePoolCyclingDetails:       details.NodePoolCyclingDetails,
	}
	nodePool.Nodes = fakeNodesForPool(&nodePool)
	f.nodePools[id] = nodePool
	f.workRequests[workRequestID] = fakeWorkRequestResource{entityType: "nodepool", id: id}
	return oke.CreateNodePoolResponse{
		OpcWorkRequestId: common.String(workRequestID),
		OpcRequestId:     common.String("request-create-" + id),
	}, nil
}

func (f *fakeContainerEngineClient) GetNodePool(_ context.Context, request oke.GetNodePoolRequest) (oke.GetNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodePoolInspectCount++
	nodePool, ok := f.nodePools[stringValue(request.NodePoolId)]
	if !ok {
		return oke.GetNodePoolResponse{}, ociutil.ErrNotFound
	}
	return oke.GetNodePoolResponse{NodePool: nodePool}, nil
}

func (f *fakeContainerEngineClient) ListNodePools(_ context.Context, request oke.ListNodePoolsRequest) (oke.ListNodePoolsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodePoolInspectCount++
	items := make([]oke.NodePoolSummary, 0, len(f.nodePools))
	for _, nodePool := range f.nodePools {
		if request.Name != nil && stringValue(nodePool.Name) != stringValue(request.Name) {
			continue
		}
		items = append(items, nodePoolSummary(nodePool))
	}
	return oke.ListNodePoolsResponse{Items: items}, nil
}

func (f *fakeContainerEngineClient) UpdateNodePool(_ context.Context, request oke.UpdateNodePoolRequest) (oke.UpdateNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(updateNodePoolOperation); err != nil {
		return oke.UpdateNodePoolResponse{}, err
	}
	id := stringValue(request.NodePoolId)
	nodePool, ok := f.nodePools[id]
	if !ok {
		return oke.UpdateNodePoolResponse{}, ociutil.ErrNotFound
	}
	f.nodePoolUpdateCount++
	details := request.UpdateNodePoolDetails
	nodePool.Name = details.Name
	nodePool.KubernetesVersion = details.KubernetesVersion
	nodePool.NodeShape = details.NodeShape
	nodePool.NodeShapeConfig = normalizeUpdateNodeShapeConfig(details.NodeShapeConfig)
	nodePool.NodeSourceDetails = normalizeNodeSource(details.NodeSourceDetails)
	nodePool.SshPublicKey = details.SshPublicKey
	nodePool.NodeMetadata = cloneStringMap(details.NodeMetadata)
	nodePool.InitialNodeLabels = append([]oke.KeyValue(nil), details.InitialNodeLabels...)
	if details.NodeConfigDetails != nil {
		applyNodePoolConfigUpdate(nodePool.NodeConfigDetails, details.NodeConfigDetails)
	}
	if details.NodeEvictionNodePoolSettings != nil {
		nodePool.NodeEvictionNodePoolSettings = details.NodeEvictionNodePoolSettings
	}
	if details.NodePoolCyclingDetails != nil {
		nodePool.NodePoolCyclingDetails = details.NodePoolCyclingDetails
	}
	nodePool.Nodes = fakeNodesForPool(&nodePool)
	nodePool.LifecycleState = f.nodePoolUpdateState
	f.nodePools[id] = nodePool
	return oke.UpdateNodePoolResponse{OpcWorkRequestId: common.String("work-request-update-" + id)}, nil
}

func (f *fakeContainerEngineClient) DeleteNodePool(_ context.Context, request oke.DeleteNodePoolRequest) (oke.DeleteNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(deleteNodePoolOperation); err != nil {
		return oke.DeleteNodePoolResponse{}, err
	}
	id := stringValue(request.NodePoolId)
	if _, ok := f.nodePools[id]; !ok {
		return oke.DeleteNodePoolResponse{}, ociutil.ErrNotFound
	}
	delete(f.nodePools, id)
	f.nodePoolDeleteCount++
	return oke.DeleteNodePoolResponse{OpcWorkRequestId: common.String("work-request-delete-" + id)}, nil
}

func (f *fakeContainerEngineClient) CreateVirtualNodePool(_ context.Context, request oke.CreateVirtualNodePoolRequest) (oke.CreateVirtualNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(createVirtualNodePoolOperation); err != nil {
		return oke.CreateVirtualNodePoolResponse{}, err
	}
	f.virtualNodePoolCreateCount++
	id := nextFakeOCID("virtualnodepool")
	workRequestID := "work-request-create-" + id
	details := request.CreateVirtualNodePoolDetails
	pool := oke.VirtualNodePool{
		Id:                       common.String(id),
		CompartmentId:            details.CompartmentId,
		ClusterId:                details.ClusterId,
		DisplayName:              details.DisplayName,
		KubernetesVersion:        common.String("v1.34.1"),
		PlacementConfigurations:  append([]oke.PlacementConfiguration(nil), details.PlacementConfigurations...),
		InitialVirtualNodeLabels: append([]oke.InitialVirtualNodeLabel(nil), details.InitialVirtualNodeLabels...),
		Taints:                   append([]oke.Taint(nil), details.Taints...),
		Size:                     details.Size,
		NsgIds:                   append([]string(nil), details.NsgIds...),
		PodConfiguration:         clonePodConfiguration(details.PodConfiguration),
		LifecycleState:           f.virtualNodePoolCreateState,
		FreeformTags:             cloneStringMap(details.FreeformTags),
		DefinedTags:              cloneDefinedTags(details.DefinedTags),
		VirtualNodeTags:          details.VirtualNodeTags,
	}
	f.virtualNodePools[id] = pool
	f.workRequests[workRequestID] = fakeWorkRequestResource{entityType: "VirtualNodePool", id: id}
	return oke.CreateVirtualNodePoolResponse{
		OpcWorkRequestId: common.String(workRequestID),
		OpcRequestId:     common.String("request-create-" + id),
	}, nil
}

func (f *fakeContainerEngineClient) GetVirtualNodePool(_ context.Context, request oke.GetVirtualNodePoolRequest) (oke.GetVirtualNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePoolInspectCount++
	pool, ok := f.virtualNodePools[stringValue(request.VirtualNodePoolId)]
	if !ok {
		return oke.GetVirtualNodePoolResponse{}, ociutil.ErrNotFound
	}
	return oke.GetVirtualNodePoolResponse{VirtualNodePool: pool}, nil
}

func (f *fakeContainerEngineClient) ListVirtualNodePools(_ context.Context, request oke.ListVirtualNodePoolsRequest) (oke.ListVirtualNodePoolsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePoolInspectCount++
	items := make([]oke.VirtualNodePoolSummary, 0, len(f.virtualNodePools))
	for _, pool := range f.virtualNodePools {
		if request.Name != nil && stringValue(pool.DisplayName) != stringValue(request.Name) {
			continue
		}
		items = append(items, virtualNodePoolSummary(pool))
	}
	return oke.ListVirtualNodePoolsResponse{Items: items}, nil
}

func (f *fakeContainerEngineClient) UpdateVirtualNodePool(_ context.Context, request oke.UpdateVirtualNodePoolRequest) (oke.UpdateVirtualNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(updateVirtualNodePoolOperation); err != nil {
		return oke.UpdateVirtualNodePoolResponse{}, err
	}
	id := stringValue(request.VirtualNodePoolId)
	pool, ok := f.virtualNodePools[id]
	if !ok {
		return oke.UpdateVirtualNodePoolResponse{}, ociutil.ErrNotFound
	}
	f.virtualNodePoolUpdateCount++
	details := request.UpdateVirtualNodePoolDetails
	pool.DisplayName = details.DisplayName
	pool.InitialVirtualNodeLabels = append([]oke.InitialVirtualNodeLabel(nil), details.InitialVirtualNodeLabels...)
	pool.Taints = append([]oke.Taint(nil), details.Taints...)
	pool.Size = details.Size
	pool.PlacementConfigurations = append([]oke.PlacementConfiguration(nil), details.PlacementConfigurations...)
	pool.NsgIds = append([]string(nil), details.NsgIds...)
	pool.PodConfiguration = clonePodConfiguration(details.PodConfiguration)
	if details.FreeformTags != nil {
		pool.FreeformTags = cloneStringMap(details.FreeformTags)
	}
	if details.DefinedTags != nil {
		pool.DefinedTags = cloneDefinedTags(details.DefinedTags)
	}
	if details.VirtualNodeTags != nil {
		pool.VirtualNodeTags = details.VirtualNodeTags
	}
	pool.LifecycleState = f.virtualNodePoolUpdateState
	f.virtualNodePools[id] = pool
	return oke.UpdateVirtualNodePoolResponse{OpcWorkRequestId: common.String("work-request-update-" + id)}, nil
}

func (f *fakeContainerEngineClient) DeleteVirtualNodePool(_ context.Context, request oke.DeleteVirtualNodePoolRequest) (oke.DeleteVirtualNodePoolResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.operationFailureLocked(deleteVirtualNodePoolOperation); err != nil {
		return oke.DeleteVirtualNodePoolResponse{}, err
	}
	id := stringValue(request.VirtualNodePoolId)
	if _, ok := f.virtualNodePools[id]; !ok {
		return oke.DeleteVirtualNodePoolResponse{}, ociutil.ErrNotFound
	}
	delete(f.virtualNodePools, id)
	f.virtualNodePoolDeleteCount++
	return oke.DeleteVirtualNodePoolResponse{OpcWorkRequestId: common.String("work-request-delete-" + id)}, nil
}

func (f *fakeContainerEngineClient) ListVirtualNodes(_ context.Context, request oke.ListVirtualNodesRequest) (oke.ListVirtualNodesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.virtualNodePoolInspectCount++
	f.virtualNodeListCount++
	pool, ok := f.virtualNodePools[stringValue(request.VirtualNodePoolId)]
	if !ok {
		return oke.ListVirtualNodesResponse{}, ociutil.ErrNotFound
	}
	items := fakeVirtualNodesForPool(&pool)
	f.lastVirtualNodeListSize = len(items)
	return oke.ListVirtualNodesResponse{Items: items}, nil
}

func normalizeNodePoolConfig(input *oke.CreateNodePoolNodeConfigDetails) *oke.NodePoolNodeConfigDetails {
	if input == nil {
		return &oke.NodePoolNodeConfigDetails{}
	}
	podNetwork := input.NodePoolPodNetworkOptionDetails
	if details, ok := podNetwork.(oke.OciVcnIpNativeNodePoolPodNetworkOptionDetails); ok {
		if details.MaxPodsPerNode == nil {
			details.MaxPodsPerNode = common.Int(31)
		}
		podNetwork = details
	}
	return &oke.NodePoolNodeConfigDetails{
		Size:                            input.Size,
		NsgIds:                          append([]string(nil), input.NsgIds...),
		KmsKeyId:                        input.KmsKeyId,
		IsPvEncryptionInTransitEnabled:  input.IsPvEncryptionInTransitEnabled,
		FreeformTags:                    cloneStringMap(input.FreeformTags),
		DefinedTags:                     cloneDefinedTags(input.DefinedTags),
		PlacementConfigs:                append([]oke.NodePoolPlacementConfigDetails(nil), input.PlacementConfigs...),
		NodePoolPodNetworkOptionDetails: podNetwork,
	}
}

func applyNodePoolConfigUpdate(actual *oke.NodePoolNodeConfigDetails, update *oke.UpdateNodePoolNodeConfigDetails) {
	if actual == nil || update == nil {
		return
	}
	if update.Size != nil {
		actual.Size = update.Size
	}
	actual.NsgIds = append([]string(nil), update.NsgIds...)
	actual.KmsKeyId = update.KmsKeyId
	actual.IsPvEncryptionInTransitEnabled = update.IsPvEncryptionInTransitEnabled
	if len(update.PlacementConfigs) > 0 {
		actual.PlacementConfigs = append([]oke.NodePoolPlacementConfigDetails(nil), update.PlacementConfigs...)
	}
	if update.NodePoolPodNetworkOptionDetails != nil {
		podNetwork := update.NodePoolPodNetworkOptionDetails
		if details, ok := podNetwork.(oke.OciVcnIpNativeNodePoolPodNetworkOptionDetails); ok {
			if details.MaxPodsPerNode == nil {
				details.MaxPodsPerNode = common.Int(31)
			}
			podNetwork = details
		}
		actual.NodePoolPodNetworkOptionDetails = podNetwork
	}
}

func normalizeNodeShapeConfig(input *oke.CreateNodeShapeConfigDetails) *oke.NodeShapeConfig {
	if input == nil {
		return nil
	}
	return &oke.NodeShapeConfig{Ocpus: input.Ocpus, MemoryInGBs: input.MemoryInGBs}
}

func normalizeUpdateNodeShapeConfig(input *oke.UpdateNodeShapeConfigDetails) *oke.NodeShapeConfig {
	if input == nil {
		return nil
	}
	return &oke.NodeShapeConfig{Ocpus: input.Ocpus, MemoryInGBs: input.MemoryInGBs}
}

func normalizeNodeSource(input oke.NodeSourceDetails) oke.NodeSourceDetails {
	switch source := input.(type) {
	case *oke.NodeSourceViaImageDetails:
		return *source
	case oke.NodeSourceViaImageDetails:
		return source
	default:
		return input
	}
}

func fakeNodesForPool(nodePool *oke.NodePool) []oke.Node {
	if nodePool == nil || nodePool.NodeConfigDetails == nil || nodePool.NodeConfigDetails.Size == nil {
		return nil
	}
	var availabilityDomain, subnetID *string
	if len(nodePool.NodeConfigDetails.PlacementConfigs) > 0 {
		availabilityDomain = nodePool.NodeConfigDetails.PlacementConfigs[0].AvailabilityDomain
		subnetID = nodePool.NodeConfigDetails.PlacementConfigs[0].SubnetId
	}
	nodes := make([]oke.Node, 0, *nodePool.NodeConfigDetails.Size)
	for i := 0; i < *nodePool.NodeConfigDetails.Size; i++ {
		number := strconv.Itoa(i + 1)
		nodes = append(nodes, oke.Node{
			Id:                 common.String("ocid1.instance.oc1..managed-node-" + number),
			Name:               common.String("managed-node-" + number),
			KubernetesVersion:  nodePool.KubernetesVersion,
			AvailabilityDomain: availabilityDomain,
			SubnetId:           subnetID,
			NodePoolId:         nodePool.Id,
			LifecycleState:     oke.NodeLifecycleStateActive,
		})
	}
	return nodes
}

func nodePoolSummary(nodePool oke.NodePool) oke.NodePoolSummary {
	return oke.NodePoolSummary{
		Id:                           nodePool.Id,
		LifecycleState:               nodePool.LifecycleState,
		CompartmentId:                nodePool.CompartmentId,
		ClusterId:                    nodePool.ClusterId,
		Name:                         nodePool.Name,
		KubernetesVersion:            nodePool.KubernetesVersion,
		NodeShapeConfig:              nodePool.NodeShapeConfig,
		NodeSourceDetails:            nodePool.NodeSourceDetails,
		NodeShape:                    nodePool.NodeShape,
		InitialNodeLabels:            append([]oke.KeyValue(nil), nodePool.InitialNodeLabels...),
		SshPublicKey:                 nodePool.SshPublicKey,
		NodeConfigDetails:            nodePool.NodeConfigDetails,
		FreeformTags:                 cloneStringMap(nodePool.FreeformTags),
		DefinedTags:                  cloneDefinedTags(nodePool.DefinedTags),
		NodeEvictionNodePoolSettings: nodePool.NodeEvictionNodePoolSettings,
		NodePoolCyclingDetails:       nodePool.NodePoolCyclingDetails,
	}
}

func clonePodConfiguration(input *oke.PodConfiguration) *oke.PodConfiguration {
	if input == nil {
		return nil
	}
	return &oke.PodConfiguration{
		SubnetId: input.SubnetId,
		Shape:    input.Shape,
		NsgIds:   append([]string(nil), input.NsgIds...),
	}
}

func virtualNodePoolSummary(pool oke.VirtualNodePool) oke.VirtualNodePoolSummary {
	return oke.VirtualNodePoolSummary{
		Id:                       pool.Id,
		CompartmentId:            pool.CompartmentId,
		ClusterId:                pool.ClusterId,
		DisplayName:              pool.DisplayName,
		KubernetesVersion:        pool.KubernetesVersion,
		PlacementConfigurations:  append([]oke.PlacementConfiguration(nil), pool.PlacementConfigurations...),
		InitialVirtualNodeLabels: append([]oke.InitialVirtualNodeLabel(nil), pool.InitialVirtualNodeLabels...),
		Taints:                   append([]oke.Taint(nil), pool.Taints...),
		Size:                     pool.Size,
		NsgIds:                   append([]string(nil), pool.NsgIds...),
		PodConfiguration:         clonePodConfiguration(pool.PodConfiguration),
		LifecycleState:           pool.LifecycleState,
		FreeformTags:             cloneStringMap(pool.FreeformTags),
		DefinedTags:              cloneDefinedTags(pool.DefinedTags),
		VirtualNodeTags:          pool.VirtualNodeTags,
	}
}

func fakeVirtualNodesForPool(pool *oke.VirtualNodePool) []oke.VirtualNodeSummary {
	if pool == nil || pool.Size == nil {
		return nil
	}
	var availabilityDomain, faultDomain, subnetID *string
	if len(pool.PlacementConfigurations) > 0 {
		availabilityDomain = pool.PlacementConfigurations[0].AvailabilityDomain
		if len(pool.PlacementConfigurations[0].FaultDomain) > 0 {
			faultDomain = common.String(pool.PlacementConfigurations[0].FaultDomain[0])
		}
		subnetID = pool.PlacementConfigurations[0].SubnetId
	}
	nodes := make([]oke.VirtualNodeSummary, 0, *pool.Size)
	for i := 0; i < *pool.Size; i++ {
		number := strconv.Itoa(i + 1)
		nodes = append(nodes, oke.VirtualNodeSummary{
			Id:                 common.String("ocid1.virtualnode.oc1..integration-" + number),
			DisplayName:        common.String("virtual-node-" + number),
			VirtualNodePoolId:  pool.Id,
			KubernetesVersion:  pool.KubernetesVersion,
			AvailabilityDomain: availabilityDomain,
			FaultDomain:        faultDomain,
			SubnetId:           subnetID,
			NsgIds:             append([]string(nil), pool.NsgIds...),
			LifecycleState:     oke.VirtualNodeLifecycleStateActive,
		})
	}
	return nodes
}

func normalizedOKEOptions(input *oke.ClusterCreateOptions) *oke.ClusterCreateOptions {
	options := &oke.ClusterCreateOptions{}
	if input != nil {
		*options = *input
	}
	if options.AdmissionControllerOptions == nil {
		options.AdmissionControllerOptions = &oke.AdmissionControllerOptions{
			IsPodSecurityPolicyEnabled: common.Bool(false),
		}
	}
	if options.AddOns == nil {
		options.AddOns = &oke.AddOnOptions{
			IsTillerEnabled:              common.Bool(false),
			IsKubernetesDashboardEnabled: common.Bool(false),
		}
	}
	return options
}

func cloneDefinedTags(input map[string]map[string]interface{}) map[string]map[string]interface{} {
	if input == nil {
		return nil
	}
	output := make(map[string]map[string]interface{}, len(input))
	for namespace, tags := range input {
		output[namespace] = make(map[string]interface{}, len(tags))
		for key, value := range tags {
			output[namespace][key] = value
		}
	}
	return output
}

var _ okeservice.Client = &fakeContainerEngineClient{}
