/*
Copyright (c) 2021, 2022 Oracle and/or its affiliates.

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

package controllers

import (
	"context"
	"reflect"
	"strings"

	"github.com/go-logr/logr"
	infrastructurev1beta2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	cloudutil "github.com/oracle/cluster-api-provider-oci/cloud/util"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/annotations"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	v1beta1patch "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/patch"
	"sigs.k8s.io/cluster-api/util/predicates"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// OCIManagedClusterReconciler reconciles a OciCluster object
type OCIManagedClusterReconciler struct {
	client.Client
	Scheme         *runtime.Scheme
	Recorder       record.EventRecorder
	Region         string
	ClientProvider *scope.ClientProvider
}

//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedclusters,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedclusters/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedclusters/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the machine closer to the desired state.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.8.3/pkg/reconcile
func (r *OCIManagedClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (result ctrl.Result, reterr error) {
	logger := log.FromContext(ctx)
	logger = logger.WithValues(scope.OCIManagedClusterKind, req.NamespacedName)

	logger.Info("Inside cluster reconciler")

	// Fetch the OCIManagedCluster instance
	ociCluster := &infrastructurev1beta2.OCIManagedCluster{}
	err := r.Get(ctx, req.NamespacedName, ociCluster)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if annotations.IsExternallyManaged(ociCluster) {
		return ctrl.Result{}, nil
	}

	// Fetch the Cluster.
	cluster, err := util.GetOwnerCluster(ctx, r.Client, ociCluster.ObjectMeta)
	if err != nil {
		return ctrl.Result{}, err
	}
	if cluster == nil {
		r.Recorder.Eventf(ociCluster, corev1.EventTypeNormal, "OwnerRefNotSet", "Cluster Controller has not yet set OwnerRef")
		logger.Info("Cluster Controller has not yet set OwnerRef")
		return ctrl.Result{}, nil
	}

	// Return early if the object or Cluster is paused.
	if annotations.IsPaused(cluster, ociCluster) {
		r.Recorder.Eventf(ociCluster, corev1.EventTypeNormal, "ClusterPaused", "Cluster is paused")
		logger.Info("OCIManagedCluster or linked Cluster is marked as paused. Won't reconcile")
		return ctrl.Result{}, nil
	}

	// Return early if the object or Cluster is paused.
	if annotations.IsPaused(cluster, ociCluster) {
		logger.Info("OCIManagedCluster or linked Cluster is marked as paused. Won't reconcile")
		return ctrl.Result{}, nil
	}

	helper, err := v1beta1patch.NewHelper(ociCluster, r.Client)
	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "failed to init patch helper")
	}

	clusterReadyType := string(infrastructurev1beta2.ClusterReadyCondition)
	previousClusterReady := v1beta2conditions.Get(ociCluster, clusterReadyType).DeepCopy()
	// Persist conditions set during client initialization as well as during reconciliation.
	defer func() {
		logger.Info("Patching managed cluster status")
		v1beta1conditions.SetSummary(ociCluster)
		if !ociCluster.GetDeletionTimestamp().IsZero() {
			v1beta2conditions.Set(ociCluster, metav1.Condition{
				Type:   clusterv1.DeletingCondition,
				Status: metav1.ConditionTrue,
				Reason: clusterv1.DeletingReason,
			})
			v1beta2conditions.Set(ociCluster, metav1.Condition{
				Type:    clusterv1.ReadyCondition,
				Status:  metav1.ConditionFalse,
				Reason:  clusterv1.DeletingReason,
				Message: "Infrastructure is being deleted",
			})
		} else {
			// Keep the last readiness when an error prevents a new readiness observation.
			if reterr == nil || !reflect.DeepEqual(previousClusterReady, v1beta2conditions.Get(ociCluster, clusterReadyType)) {
				if err := v1beta2conditions.SetSummaryCondition(ociCluster, ociCluster, clusterv1.ReadyCondition, v1beta2conditions.ForConditionTypes{clusterReadyType}); err != nil {
					v1beta2conditions.Set(ociCluster, metav1.Condition{
						Type:    clusterv1.ReadyCondition,
						Status:  metav1.ConditionUnknown,
						Reason:  infrastructurev1beta2.NotReconciledReason,
						Message: err.Error(),
					})
				}
			}
			// CAPI reads the modern list as soon as it exists. Keep legacy Ready visible until we can report modern Ready.
			if v1beta2conditions.Has(ociCluster, clusterv1.ReadyCondition) {
				v1beta2conditions.Set(ociCluster, metav1.Condition{
					Type:   clusterv1.DeletingCondition,
					Status: metav1.ConditionFalse,
					Reason: clusterv1.NotDeletingReason,
				})
			}
		}

		if err := helper.Patch(ctx, ociCluster, v1beta1patch.WithOwnedConditions{
			Conditions: []clusterv1beta1.ConditionType{clusterv1beta1.ReadyCondition, infrastructurev1beta2.ClusterReadyCondition},
		}, v1beta1patch.WithOwnedV1Beta2Conditions{
			Conditions: []string{clusterv1.ReadyCondition, clusterv1.DeletingCondition, string(infrastructurev1beta2.ClusterReadyCondition)},
		}); err != nil && reterr == nil {
			reterr = err
		}
	}()

	clusterAccessor := scope.OCIManagedCluster{
		OCIManagedCluster: ociCluster,
	}
	clientProvider, clusterRegion, clients, err := cloudutil.InitClientsAndRegion(ctx, r.Client, r.Region, clusterAccessor, r.ClientProvider)
	if err != nil {
		return ctrl.Result{}, err
	}

	clusterScope, err := scope.NewClusterScope(scope.ClusterScopeParams{
		Client:             r.Client,
		Logger:             &logger,
		Cluster:            cluster,
		OCIClusterAccessor: clusterAccessor,
		ClientProvider:     clientProvider,
		VCNClient:          clients.VCNClient,
		LoadBalancerClient: clients.LoadBalancerClient,
		IdentityClient:     clients.IdentityClient,
		RegionIdentifier:   clusterRegion,
	})
	if err != nil {
		logger.Error(err, "Couldn't create cluster scope")
		return ctrl.Result{}, err
	}
	err = clusterScope.SetRegionKey(ctx)
	if err != nil {
		logger.Error(err, "Couldn't get region code")
		return ctrl.Result{}, err
	}

	// Handle deleted clusters
	if !ociCluster.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, logger, clusterScope, ociCluster)
	}

	if err != nil {
		return reconcile.Result{}, errors.Errorf("failed to create scope: %+v", err)
	} else {
		return r.reconcile(ctx, logger, clusterScope, ociCluster, cluster)
	}

}

func (r *OCIManagedClusterReconciler) reconcileComponent(ctx context.Context, cluster *infrastructurev1beta2.OCIManagedCluster,
	reconciler func(context.Context) error,
	componentName string, failReason string, readyEventtype string) error {

	err := reconciler(ctx)
	if err != nil {
		r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err,
			"failed to reconcile %s", componentName).Error())
		v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, failReason, clusterv1beta1.ConditionSeverityError, "")
		v1beta2conditions.Set(cluster, metav1.Condition{
			Type:   string(infrastructurev1beta2.ClusterReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: failReason,
		})
		return errors.Wrapf(err, "failed to reconcile %s for OCIManagedCluster %s/%s", componentName, cluster.Namespace,
			cluster.Name)
	}

	trimmedComponentName := strings.ReplaceAll(componentName, " ", "")
	r.Recorder.Eventf(cluster, corev1.EventTypeNormal, readyEventtype,
		"%s is in ready state", trimmedComponentName)

	return nil
}

func (r *OCIManagedClusterReconciler) reconcile(ctx context.Context, logger logr.Logger, clusterScope scope.ClusterScopeClient, ociManagedCluster *infrastructurev1beta2.OCIManagedCluster, cluster *clusterv1.Cluster) (ctrl.Result, error) {
	// If the OCIManagedCluster doesn't have our finalizer, add it.
	controllerutil.AddFinalizer(ociManagedCluster, infrastructurev1beta2.ManagedClusterFinalizer)

	controlPlane := &infrastructurev1beta2.OCIManagedControlPlane{}
	controlPlaneRef := types.NamespacedName{
		Name:      cluster.Spec.ControlPlaneRef.Name,
		Namespace: cluster.Namespace,
	}

	if err := r.Get(ctx, controlPlaneRef, controlPlane); err != nil {
		logger.Info("Failed to get control plane ref")
		return reconcile.Result{}, errors.Wrap(err, "failed to get control plane ref")
	}

	// This below if condition specifies if the network related infrastructure needs to be reconciled. Any new
	// network related reconcilication should happen in this if condition
	if !ociManagedCluster.Spec.NetworkSpec.SkipNetworkManagement {
		err := clusterScope.SetRegionKey(ctx)
		if err != nil {
			logger.Error(err, "Couldn't get region code")
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileDRG, "DRG",
			infrastructurev1beta2.DrgReconciliationFailedReason, infrastructurev1beta2.DrgEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileVCN, "VCN",
			infrastructurev1beta2.VcnReconciliationFailedReason, infrastructurev1beta2.VcnEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileInternetGateway, "Internet Gateway",
			infrastructurev1beta2.InternetGatewayReconciliationFailedReason, infrastructurev1beta2.InternetGatewayEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileNatGateway, "NAT Gateway",
			infrastructurev1beta2.NatGatewayReconciliationFailedReason, infrastructurev1beta2.NatEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileServiceGateway, "Service Gateway",
			infrastructurev1beta2.ServiceGatewayReconciliationFailedReason, infrastructurev1beta2.ServiceGatewayEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileNSG, "Network Security Group",
			infrastructurev1beta2.NSGReconciliationFailedReason, infrastructurev1beta2.NetworkSecurityEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileRouteTable, "Route Table",
			infrastructurev1beta2.RouteTableReconciliationFailedReason, infrastructurev1beta2.RouteTableEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileSubnet, "Subnet",
			infrastructurev1beta2.SubnetReconciliationFailedReason, infrastructurev1beta2.SubnetEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileDRGVCNAttachment, "DRGVCNAttachment",
			infrastructurev1beta2.DRGVCNAttachmentReconciliationFailedReason, infrastructurev1beta2.DRGVCNAttachmentEventReady); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileDRGRPCAttachment, "DRGRPCAttachment",
			infrastructurev1beta2.DRGRPCAttachmentReconciliationFailedReason, infrastructurev1beta2.DRGRPCAttachmentEventReady); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		logger.Info("VCN Reconciliation is skipped")
	}

	if err := r.reconcileComponent(ctx, ociManagedCluster, clusterScope.ReconcileFailureDomains, "Failure Domain",
		infrastructurev1beta2.FailureDomainFailedReason, infrastructurev1beta2.FailureDomainEventReady); err != nil {
		return ctrl.Result{}, err
	}

	v1beta1conditions.MarkTrue(ociManagedCluster, infrastructurev1beta2.ClusterReadyCondition)
	v1beta2conditions.Set(ociManagedCluster, metav1.Condition{
		Type:   string(infrastructurev1beta2.ClusterReadyCondition),
		Status: metav1.ConditionTrue,
		Reason: clusterv1.ReadyReason,
	})
	ociManagedCluster.Status.Ready = true
	if controlPlane.Status.Ready {
		ociManagedCluster.Spec.ControlPlaneEndpoint = controlPlane.Spec.ControlPlaneEndpoint
	}
	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *OCIManagedClusterReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := ctrl.LoggerFrom(ctx)
	ociManagedControlPlaneMapper, err := OCIManagedControlPlaneToOCIManagedClusterMapper(r.Client, log)
	if err != nil {
		return err
	}
	err = ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrastructurev1beta2.OCIManagedCluster{}).
		WithEventFilter(predicates.ResourceNotPaused(mgr.GetScheme(), log)). // don't queue reconcile if resource is paused
		// watch OCIManagedControlPlane resources
		Watches(
			&infrastructurev1beta2.OCIManagedControlPlane{},
			handler.EnqueueRequestsFromMapFunc(ociManagedControlPlaneMapper),
		).
		Watches(
			&clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(r.clusterToInfrastructureMapFunc(log)),
			builder.WithPredicates(
				predicates.ClusterUnpaused(mgr.GetScheme(), log),
				predicates.ResourceNotPausedAndHasFilterLabel(mgr.GetScheme(), log, ""),
			),
		).
		Complete(r)
	if err != nil {
		return errors.Wrapf(err, "error creating controller")
	}

	return nil
}

// ClusterToInfrastructureMapFunc returns a handler.ToRequestsFunc that watches for
// Cluster events and returns reconciliation requests for an infrastructure provider object.
func (r *OCIManagedClusterReconciler) clusterToInfrastructureMapFunc(log logr.Logger) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []reconcile.Request {
		c, ok := o.(*clusterv1.Cluster)
		if !ok {
			return nil
		}

		// Make sure the ref is set
		if !c.Spec.InfrastructureRef.IsDefined() {
			log.V(4).Info("Cluster does not have an InfrastructureRef, skipping mapping.")
			return nil
		}

		if c.Spec.InfrastructureRef.Kind != "OCIManagedCluster" {
			log.V(4).Info("Cluster has an InfrastructureRef for a different type, skipping mapping.")
			return nil
		}

		ociCluster := &infrastructurev1beta2.OCIManagedCluster{}
		key := types.NamespacedName{Namespace: c.Namespace, Name: c.Spec.InfrastructureRef.Name}

		if err := r.Get(ctx, key, ociCluster); err != nil {
			log.V(4).Error(err, "Failed to get OCI cluster")
			return nil
		}

		if annotations.IsExternallyManaged(ociCluster) {
			log.V(4).Info("OCIManagedCluster is externally managed, skipping mapping.")
			return nil
		}

		log.V(4).Info("Adding request.", "ociCluster", c.Spec.InfrastructureRef.Name)

		return []reconcile.Request{
			{
				NamespacedName: client.ObjectKey{
					Namespace: c.Namespace,
					Name:      c.Spec.InfrastructureRef.Name,
				},
			},
		}
	}
}

func (r *OCIManagedClusterReconciler) reconcileDelete(ctx context.Context, logger logr.Logger, clusterScope scope.ClusterScopeClient, cluster *infrastructurev1beta2.OCIManagedCluster) (ctrl.Result, error) {
	// This below if condition specifies if the network related infrastructure needs to be reconciled. Any new
	// network related reconcilication should happen in this if condition
	if !cluster.Spec.NetworkSpec.SkipNetworkManagement {
		err := clusterScope.DeleteDRGRPCAttachment(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete DRG RPC attachment").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.DRGRPCAttachmentReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.DRGRPCAttachmentReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete DRG RPC Attachment  for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteDRGVCNAttachment(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete DRG VCN attachment").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.DRGVCNAttachmentReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.DRGVCNAttachmentReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete DRG VCN Attachment  for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteNSGs(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Network Security Group").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.NSGReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.NSGReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete Network Security Groups for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteSubnets(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Subnet").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.SubnetReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.SubnetReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete subnet for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteRouteTables(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Route Table").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.RouteTableReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.RouteTableReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete RouteTables for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteSecurityLists(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Security Lists").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.SecurityListReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.SecurityListReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete SecurityLists for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteServiceGateway(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Service Gateway").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.ServiceGatewayReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.ServiceGatewayReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete ServiceGateway for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteNatGateway(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete NAT Gateway").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.NatGatewayReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.NatGatewayReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete NatGateway for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteInternetGateway(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete Internet Gateway").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.InternetGatewayReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.InternetGatewayReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete InternetGateway for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteVCN(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete VCN").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.VcnReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.VcnReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete VCN for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

		err = clusterScope.DeleteDRG(ctx)
		if err != nil {
			r.Recorder.Event(cluster, corev1.EventTypeWarning, "ReconcileError", errors.Wrapf(err, "failed to delete DRG").Error())
			v1beta1conditions.MarkFalse(cluster, infrastructurev1beta2.ClusterReadyCondition, infrastructurev1beta2.DrgReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(cluster, metav1.Condition{
				Type:   string(infrastructurev1beta2.ClusterReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrastructurev1beta2.DrgReconciliationFailedReason,
			})
			return ctrl.Result{}, errors.Wrapf(err, "failed to delete DRG for OCIManagedCluster %s/%s", cluster.Namespace, cluster.Name)
		}

	} else {
		logger.Info("VCN Reconciliation is skipped, none of the VCN related resources will be deleted")
	}
	controllerutil.RemoveFinalizer(cluster, infrastructurev1beta2.ManagedClusterFinalizer)

	return reconcile.Result{}, nil
}

func OCIManagedControlPlaneToOCIManagedClusterMapper(c client.Client, log logr.Logger) (handler.MapFunc, error) {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		ociManagedControlPlane, ok := o.(*infrastructurev1beta2.OCIManagedControlPlane)
		if !ok {
			log.Error(errors.Errorf("expected an OCIManagedControlPlane, got %T instead", o), "failed to map OCIManagedControlPlane")
			return nil
		}

		log = log.WithValues("OCIManagedControlPlane", ociManagedControlPlane.Name, "Namespace", ociManagedControlPlane.Namespace)

		// Don't handle deleted OCIManagedControlPlanes
		if !ociManagedControlPlane.ObjectMeta.DeletionTimestamp.IsZero() {
			log.V(4).Info("OCIManagedControlPlane has a deletion timestamp, skipping mapping.")
			return nil
		}

		cluster, err := util.GetOwnerCluster(ctx, c, ociManagedControlPlane.ObjectMeta)
		if err != nil {
			log.Error(err, "failed to get the owning cluster")
			return nil
		}

		if cluster == nil {
			log.Error(err, "cluster has not set owner ref yet")
			return nil
		}

		ref := cluster.Spec.InfrastructureRef
		if ref.Name == "" {
			return nil
		}

		return []ctrl.Request{
			{
				NamespacedName: types.NamespacedName{
					Namespace: cluster.Namespace,
					Name:      ref.Name,
				},
			},
		}
	}, nil
}
