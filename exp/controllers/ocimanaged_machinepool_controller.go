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
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/go-logr/logr"
	infrastructurev1beta2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil/ptr"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	cloudutil "github.com/oracle/cluster-api-provider-oci/cloud/util"
	expV1Beta1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta1"
	infrav2exp "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	"github.com/oracle/oci-go-sdk/v65/common"
	oke "github.com/oracle/oci-go-sdk/v65/containerengine"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/annotations"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	"sigs.k8s.io/cluster-api/util/predicates"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// OCIManagedMachinePoolReconciler reconciles a OCIManagedMachinePool object
type OCIManagedMachinePoolReconciler struct {
	client.Client
	apiReader      client.Reader
	Scheme         *runtime.Scheme
	Recorder       record.EventRecorder
	ClientProvider *scope.ClientProvider
	Region         string
}

//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedmachinepools,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedmachinepools/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machinepools;machinepools/status,verbs=get;list;watch
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ocimanagedmachinepools/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the machinepool closer to the desired state.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.8.3/pkg/reconcile
func (r *OCIManagedMachinePoolReconciler) Reconcile(ctx context.Context, req ctrl.Request) (result ctrl.Result, reterr error) {
	logger := log.FromContext(ctx)
	logger.Info("Got reconciliation event for managedmachine pool")

	// Fetch the OCIManagedMachinePool.
	ociManagedMachinePool := &infrav2exp.OCIManagedMachinePool{}
	err := r.Get(ctx, req.NamespacedName, ociManagedMachinePool)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Fetch the CAPI MachinePool
	machinePool, err := getOwnerMachinePool(ctx, r.Client, ociManagedMachinePool.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if machinePool == nil {
		r.Recorder.Eventf(ociManagedMachinePool, corev1.EventTypeNormal, "OwnerRefNotSet", "Cluster Controller has not yet set OwnerRef")
		logger.Info("MachinePool Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}
	logger = logger.WithValues("machinePool", machinePool.Name)

	// Fetch the Cluster.
	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, ociManagedMachinePool.ObjectMeta)
	if err != nil {
		r.Recorder.Eventf(ociManagedMachinePool, corev1.EventTypeWarning, "ClusterDoesNotExist", "MachinePool is missing cluster label or cluster does not exist")
		logger.Info("MachinePool is missing cluster label or cluster does not exist")
		return reconcile.Result{}, nil
	}
	logger = logger.WithValues("cluster", cluster.Name)

	// Return early if the object or Cluster is paused.
	if annotations.IsPaused(cluster, ociManagedMachinePool) {
		logger.Info("OCIMachinePool or linked Cluster is marked as paused. Won't reconcile")
		return ctrl.Result{}, nil
	}

	// Report deletion even if a prerequisite prevents creating the OCI scope.
	var machinePoolScope *scope.ManagedMachinePoolScope
	defer func() {
		if machinePoolScope == nil && !ociManagedMachinePool.GetDeletionTimestamp().IsZero() {
			if err := cloudutil.PatchDeletingReadyConditions(ctx, r.Client, ociManagedMachinePool); err != nil && reterr == nil {
				reterr = err
			}
		}
	}()

	ociManagedCluster := &infrastructurev1beta2.OCIManagedCluster{}
	ociClusterName := client.ObjectKey{
		Namespace: cluster.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}

	if err := r.Client.Get(ctx, ociClusterName, ociManagedCluster); err != nil {
		logger.Info("Cluster is not available yet")
		r.Recorder.Eventf(ociManagedMachinePool, corev1.EventTypeWarning, "ClusterNotAvailable", "Cluster is not available yet")
		logger.V(2).Info("OCICluster is not available yet")
		return ctrl.Result{}, nil
	}

	clusterAccessor := scope.OCIManagedCluster{
		OCIManagedCluster: ociManagedCluster,
	}
	_, _, clients, err := cloudutil.InitClientsAndRegion(ctx, r.Client, r.Region, clusterAccessor, r.ClientProvider)
	if err != nil {
		return ctrl.Result{}, err
	}

	controlPlane := &infrastructurev1beta2.OCIManagedControlPlane{}
	controlPlaneRef := types.NamespacedName{
		Name:      cluster.Spec.ControlPlaneRef.Name,
		Namespace: cluster.Namespace,
	}

	if err := r.Get(ctx, controlPlaneRef, controlPlane); err != nil {
		return reconcile.Result{}, errors.Wrap(err, "failed to get control plane ref")
	}

	// Create the machine pool scope
	machinePoolScope, err = scope.NewManagedMachinePoolScope(scope.ManagedMachinePoolScopeParams{
		Client:                  r.Client,
		ComputeManagementClient: clients.ComputeManagementClient,
		Logger:                  &logger,
		Cluster:                 cluster,
		OCIManagedCluster:       ociManagedCluster,
		MachinePool:             machinePool,
		OCIManagedMachinePool:   ociManagedMachinePool,
		ContainerEngineClient:   clients.ContainerEngineClient,
		OCIManagedControlPlane:  controlPlane,
	})
	if err != nil {
		return ctrl.Result{}, errors.Errorf("failed to create scope: %+v", err)
	}

	// Always close the scope when exiting this function so we can persist any OCIManagedMachinePool changes.
	defer func() {
		if !ociManagedMachinePool.GetDeletionTimestamp().IsZero() {
			cloudutil.SetDeletingReadyConditions(ociManagedMachinePool)
		} else {
			v1beta2conditions.Set(ociManagedMachinePool, metav1.Condition{
				Type:   clusterv1.DeletingCondition,
				Status: metav1.ConditionFalse,
				Reason: clusterv1.NotDeletingReason,
			})
			if reterr != nil {
				v1beta2conditions.Set(ociManagedMachinePool, metav1.Condition{
					Type:    clusterv1.ReadyCondition,
					Status:  metav1.ConditionFalse,
					Reason:  infrastructurev1beta2.ReconcileFailedReason,
					Message: "Please check controller logs for errors",
				})
			} else {
				componentConditions := []string{string(infrav2exp.NodePoolReadyCondition), infrav2exp.MachinePoolMachinesReadyCondition}
				if err := v1beta2conditions.SetSummaryCondition(ociManagedMachinePool, ociManagedMachinePool, clusterv1.ReadyCondition, v1beta2conditions.ForConditionTypes(componentConditions)); err != nil {
					v1beta2conditions.Set(ociManagedMachinePool, metav1.Condition{
						Type:    clusterv1.ReadyCondition,
						Status:  metav1.ConditionUnknown,
						Reason:  infrastructurev1beta2.NotReconciledReason,
						Message: err.Error(),
					})
				}
			}
		}
		if err := machinePoolScope.Close(ctx); err != nil && reterr == nil {
			reterr = err
		}
	}()

	// Handle deleted machines
	if !ociManagedMachinePool.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, machinePoolScope)
	}

	// Handle non-deleted machines
	return r.reconcileNormal(ctx, logger, machinePoolScope)
}

// SetupWithManager sets up the controller with the Manager.
func (r *OCIManagedMachinePoolReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	r.apiReader = mgr.GetAPIReader()
	logger := log.FromContext(ctx)
	gvk, err := apiutil.GVKForObject(new(infrav2exp.OCIManagedMachinePool), mgr.GetScheme())
	if err != nil {
		return errors.Wrapf(err, "failed to find GVK for OCIManagedMachinePool")
	}
	managedControlPlaneToManagedMachinePoolMap := managedClusterToManagedMachinePoolMapFunc(r.Client, gvk, logger)
	clusterToObjectFunc, err := util.ClusterToTypedObjectsMapper(r.Client, &expV1Beta1.OCIManagedMachinePoolList{}, mgr.GetScheme())
	if err != nil {
		return errors.Wrapf(err, "failed to create mapper for Cluster to OCIManagedMachinePool")
	}
	return ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrav2exp.OCIManagedMachinePool{}).
		Watches(
			&clusterv1.MachinePool{},
			handler.EnqueueRequestsFromMapFunc(machinePoolToInfrastructureMapFunc(infrastructurev1beta2.
				GroupVersion.WithKind(scope.OCIManagedMachinePoolKind), logger)),
		).
		Watches(
			&infrastructurev1beta2.OCIManagedCluster{},
			handler.EnqueueRequestsFromMapFunc(managedControlPlaneToManagedMachinePoolMap),
		).
		Watches(
			&clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(clusterToObjectFunc),
			builder.WithPredicates(
				predicates.ClusterPausedTransitionsOrInfrastructureProvisioned(mgr.GetScheme(), ctrl.LoggerFrom(ctx)),
			),
		).
		WithEventFilter(predicates.ResourceNotPaused(mgr.GetScheme(), ctrl.LoggerFrom(ctx))).
		Complete(r)
}

func managedClusterToManagedMachinePoolMapFunc(c client.Client, gvk schema.GroupVersionKind, log logr.Logger) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []reconcile.Request {
		ociCluster, ok := o.(*infrastructurev1beta2.OCIManagedCluster)
		if !ok {
			panic(fmt.Sprintf("Expected a OCIManagedCluster but got a %T", o))
		}

		if !ociCluster.ObjectMeta.DeletionTimestamp.IsZero() {
			return nil
		}

		cluster, err := util.GetOwnerCluster(ctx, c, ociCluster.ObjectMeta)
		if err != nil {
			log.Error(err, "couldn't get OCIManagedCluster owner ObjectKey")
			return nil
		}
		if cluster == nil {
			return nil
		}

		managedPoolForClusterList := clusterv1.MachinePoolList{}
		if err := c.List(
			ctx, &managedPoolForClusterList, client.InNamespace(cluster.Namespace), client.MatchingLabels{clusterv1.ClusterNameLabel: cluster.Name},
		); err != nil {
			log.Error(err, "couldn't list pools for cluster")
			return nil
		}

		mapFunc := machinePoolToInfrastructureMapFunc(gvk, log)

		var results []ctrl.Request
		for i := range managedPoolForClusterList.Items {
			managedPool := mapFunc(ctx, &managedPoolForClusterList.Items[i])
			results = append(results, managedPool...)
		}

		return results
	}
}

func (r *OCIManagedMachinePoolReconciler) reconcileNormal(ctx context.Context, logger logr.Logger, machinePoolScope *scope.ManagedMachinePoolScope) (ctrl.Result, error) {
	machinePoolScope.Info("Handling reconcile OCIMachinePool")
	// If the OCIMachinePool doesn't have our finalizer, add it.
	controllerutil.AddFinalizer(machinePoolScope.OCIManagedMachinePool, infrav2exp.ManagedMachinePoolFinalizer)

	if !ptr.ToBool(machinePoolScope.Cluster.Status.Initialization.InfrastructureProvisioned) {
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:    string(infrav2exp.NodePoolReadyCondition),
			Status:  metav1.ConditionFalse,
			Reason:  infrastructurev1beta2.WaitingForClusterInfrastructureReason,
			Message: "Waiting for cluster infrastructure",
		})
		logger.Info("Cluster infrastructure is not ready yet")
		return reconcile.Result{}, nil
	}

	if !machinePoolScope.OCIManagedControlPlane.Status.Ready {
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:    string(infrav2exp.NodePoolReadyCondition),
			Status:  metav1.ConditionFalse,
			Reason:  infrav2exp.WaitingForControlPlaneReason,
			Message: "Waiting for the managed control plane",
		})
		logger.Info("Cluster control plane is not ready yet")
		return reconcile.Result{}, nil
	}

	// Find existing Node Pool
	nodePool, err := machinePoolScope.FindNodePool(ctx)
	if err != nil {
		r.Recorder.Event(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeWarning, "ReconcileError", err.Error())
		v1beta1conditions.MarkUnknown(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolNotFoundReason, "")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionUnknown,
			Reason: infrav2exp.NodePoolNotFoundReason,
		})
		return ctrl.Result{}, err
	}

	if nodePool == nil {
		if nodePool, err = machinePoolScope.CreateNodePool(ctx); err != nil {
			r.Recorder.Event(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeWarning, "ReconcileError", err.Error())
			v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolProvisionFailedReason, clusterv1beta1.ConditionSeverityError, "")
			v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
				Type:   string(infrav2exp.NodePoolReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrav2exp.NodePoolProvisionFailedReason,
			})
			return ctrl.Result{}, err
		}
		// record the event only when node pool is created
		r.Recorder.Eventf(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeNormal, "NodePool",
			"Created new Node Pool: %s", machinePoolScope.OCIManagedMachinePool.GetName())
	}

	machinePoolScope.Info("Node Pool found", "NodePoolId", *nodePool.Id)
	machinePoolScope.OCIManagedMachinePool.Spec.ProviderID = common.String(fmt.Sprintf("oci://%s", *nodePool.Id))
	machinePoolScope.OCIManagedMachinePool.Spec.ID = nodePool.Id

	failureMessages := make([]string, 0)
	for _, node := range nodePool.Nodes {
		if node.NodeError != nil {
			failureMessages = append(failureMessages, *node.NodeError.Message)
		}
	}
	if len(failureMessages) > 0 {
		machinePoolScope.OCIManagedMachinePool.Status.FailureMessages = failureMessages
	}

	machinePoolScope.OCIManagedMachinePool.Status.NodepoolLifecycleState = fmt.Sprintf("%s", nodePool.LifecycleState)
	switch nodePool.LifecycleState {
	case oke.NodePoolLifecycleStateCreating:
		machinePoolScope.Info("Node Pool is creating")
		err = r.reconcileManagedMachines(ctx, err, machinePoolScope, nodePool)
		if err != nil {
			return reconcile.Result{}, err
		}
		v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolNotReadyReason, clusterv1beta1.ConditionSeverityInfo, "")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.NodePoolNotReadyReason,
		})
		return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
	case oke.NodePoolLifecycleStateUpdating:
		machinePoolScope.Info("Node Pool is updating")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:    string(infrav2exp.NodePoolReadyCondition),
			Status:  metav1.ConditionFalse,
			Reason:  infrav2exp.NodePoolUpdatingReason,
			Message: "Waiting for the pool update",
		})
		err = r.reconcileManagedMachines(ctx, err, machinePoolScope, nodePool)
		if err != nil {
			return reconcile.Result{}, err
		}
		return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
	case oke.NodePoolLifecycleStateActive:
		machinePoolScope.Info("Node pool is active")
		instanceCount, err := machinePoolScope.SetListandSetMachinePoolInstances(ctx, nodePool)
		if err != nil {
			return reconcile.Result{}, err
		}
		machinePoolScope.SetReplicaCount(instanceCount)
		machinePoolScope.OCIManagedMachinePool.Status.Ready = true
		// record the event only when pool goes from not ready to ready state
		r.Recorder.Eventf(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeNormal, "NodePoolReady",
			"Node pool is in ready state")
		v1beta1conditions.MarkTrue(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition)
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionTrue,
			Reason: clusterv1.ReadyReason,
		})
		isUpdated, err := machinePoolScope.UpdateNodePool(ctx, nodePool)
		if err != nil {
			r.Recorder.Event(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeWarning, "ReconcileError", err.Error())
			return reconcile.Result{}, err
		}
		if isUpdated {
			return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
		}
		err = r.reconcileManagedMachines(ctx, err, machinePoolScope, nodePool)
		if err != nil {
			return reconcile.Result{}, err
		}

		// we reconcile every 5 minutes in case any reconciliation have happened behind the scenes by OKE service on
		// the node pool(removing unhealthy nodes etc) which has to be percolated to machinepool machines
		return reconcile.Result{RequeueAfter: 300 * time.Second}, nil
	default:
		err := errors.Errorf("Node Pool status %s is unexpected", nodePool.LifecycleState)
		machinePoolScope.OCIManagedMachinePool.Status.FailureMessages = append(machinePoolScope.OCIManagedMachinePool.Status.FailureMessages, err.Error())
		v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolProvisionFailedReason, clusterv1beta1.ConditionSeverityError, "")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.NodePoolProvisionFailedReason,
		})
		r.Recorder.Eventf(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeWarning, "ReconcileError",
			"Node pool has invalid lifecycle state %s, lifecycle details is %s", nodePool.LifecycleState, ptr.ToString(nodePool.LifecycleDetails))
		return reconcile.Result{}, err
	}
}

func (r *OCIManagedMachinePoolReconciler) reconcileManagedMachines(ctx context.Context, err error, machinePoolScope *scope.ManagedMachinePoolScope, nodePool *oke.NodePool) error {
	specInfraMachines := make([]infrav2exp.OCIMachinePoolMachine, 0)
	var unavailableMemberOCIDs []string
	for _, node := range nodePool.Nodes {
		// deleted/failing nodes should not be added to spec
		if node.LifecycleState == oke.NodeLifecycleStateDeleted || node.LifecycleState == oke.NodeLifecycleStateFailing {
			if node.Id != nil {
				unavailableMemberOCIDs = append(unavailableMemberOCIDs, *node.Id)
			}
			continue
		}
		ready := false
		if node.LifecycleState == oke.NodeLifecycleStateActive {
			ready = true
		}
		specInfraMachines = append(specInfraMachines, infrav2exp.OCIMachinePoolMachine{
			ObjectMeta: metav1.ObjectMeta{
				Name: *node.Name,
			},
			Spec: infrav2exp.OCIMachinePoolMachineSpec{
				OCID:         node.Id,
				ProviderID:   node.Id,
				InstanceName: node.Name,
				MachineType:  infrav2exp.Managed,
			},
			Status: infrav2exp.OCIMachinePoolMachineStatus{
				Ready: ready,
			},
		})
	}
	params := cloudutil.MachineParams{
		InfraMachinePool:       machinePoolScope.OCIManagedMachinePool,
		Cluster:                machinePoolScope.Cluster,
		MachinePool:            machinePoolScope.MachinePool,
		InfraMachinePoolName:   machinePoolScope.OCIManagedMachinePool.Name,
		Namespace:              machinePoolScope.OCIManagedMachinePool.Namespace,
		SpecInfraMachines:      specInfraMachines,
		UnavailableMemberOCIDs: unavailableMemberOCIDs,
		Client:                 r.Client,
		APIReader:              r.apiReader,
		Logger:                 machinePoolScope.Logger,
		InfraMachinePoolKind:   machinePoolScope.OCIManagedMachinePool.Kind,
		InfraMachinePoolUID:    machinePoolScope.OCIManagedMachinePool.UID,
	}
	err = cloudutil.CreateMachinePoolMachinesIfNotExists(ctx, params)
	if err != nil {
		r.Recorder.Event(machinePoolScope.OCIManagedMachinePool, corev1.EventTypeWarning, "FailedToCreateNewMachines", err.Error())
		v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, clusterv1beta1.ReadyCondition, infrav2exp.FailedToCreateNewMachinesReason, clusterv1beta1.ConditionSeverityWarning, "")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   infrav2exp.MachinePoolMachinesReadyCondition,
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.FailedToCreateNewMachinesReason,
		})
		return errors.Wrap(err, "failed to create missing machines")
	}

	err = cloudutil.DeleteOrphanedMachinePoolMachines(ctx, params)
	if err != nil {
		v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, clusterv1beta1.ReadyCondition, infrav2exp.FailedToDeleteOrphanedMachinesReason, clusterv1beta1.ConditionSeverityWarning, "")
		v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
			Type:   infrav2exp.MachinePoolMachinesReadyCondition,
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.FailedToDeleteOrphanedMachinesReason,
		})
		return errors.Wrap(err, "failed to delete orphaned machines")
	}
	v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
		Type:   infrav2exp.MachinePoolMachinesReadyCondition,
		Status: metav1.ConditionTrue,
		Reason: clusterv1.ReadyReason,
	})
	return nil
}

func (r *OCIManagedMachinePoolReconciler) reconcileDelete(ctx context.Context, machinePoolScope *scope.ManagedMachinePoolScope) (_ ctrl.Result, reterr error) {
	machinePoolScope.Info("Handling deleted OCIMachinePool")
	machinePool := machinePoolScope.OCIManagedMachinePool
	// Find existing Node Pool
	nodePool, err := machinePoolScope.FindNodePool(ctx)
	if err != nil {
		if ociutil.IsNotFound(err) {
			controllerutil.RemoveFinalizer(machinePoolScope.OCIManagedMachinePool, infrav2exp.ManagedMachinePoolFinalizer)
			machinePoolScope.Info("Node pool not found, may have been deleted")
			v1beta1conditions.MarkTrue(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolNotFoundReason)
			v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
				Type:   string(infrav2exp.NodePoolReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrav2exp.NodePoolNotFoundReason,
			})
			machinePoolScope.OCIManagedMachinePool.Status.Ready = false
			return reconcile.Result{}, nil
		} else {
			return reconcile.Result{}, err
		}
	}

	if nodePool == nil {
		machinePoolScope.Info("Node Pool is not found, may have been deleted")
		controllerutil.RemoveFinalizer(machinePoolScope.OCIManagedMachinePool, infrav2exp.ManagedMachinePoolFinalizer)
		v1beta1conditions.MarkFalse(machinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolDeletedReason, clusterv1beta1.ConditionSeverityWarning, "")
		v1beta2conditions.Set(machinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.NodePoolDeletedReason,
		})
		return reconcile.Result{}, nil
	}

	machinePoolScope.Info(fmt.Sprintf("Node Pool lifecycle state is %v", nodePool.LifecycleState))
	machinePoolScope.OCIManagedMachinePool.Status.NodepoolLifecycleState = fmt.Sprintf("%s", nodePool.LifecycleState)
	switch nodePool.LifecycleState {
	case oke.NodePoolLifecycleStateDeleting:
		// Node Pool is already deleting
		machinePool.Status.Ready = false
		v1beta1conditions.MarkFalse(machinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolDeletionInProgress, clusterv1beta1.ConditionSeverityWarning, "")
		v1beta2conditions.Set(machinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.NodePoolDeletionInProgress,
		})
		r.Recorder.Eventf(machinePool, corev1.EventTypeWarning, "DeletionInProgress", "Node Pool deletion in progress")
		machinePoolScope.Info("Node Pool is deleting")
		return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
	case oke.NodePoolLifecycleStateDeleted:
		controllerutil.RemoveFinalizer(machinePoolScope.OCIManagedMachinePool, infrav2exp.ManagedMachinePoolFinalizer)
		v1beta1conditions.MarkFalse(machinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolDeletedReason, clusterv1beta1.ConditionSeverityWarning, "")
		v1beta2conditions.Set(machinePool, metav1.Condition{
			Type:   string(infrav2exp.NodePoolReadyCondition),
			Status: metav1.ConditionFalse,
			Reason: infrav2exp.NodePoolDeletedReason,
		})
		machinePoolScope.Info("Node Pool is already deleted")
		return reconcile.Result{}, nil
	default:
		err = machinePoolScope.DeleteNodePool(ctx, nodePool)
		if err != nil {
			machinePoolScope.Error(err, "Terminate node pool request failed")
			return ctrl.Result{}, err
		} else {
			machinePoolScope.OCIManagedMachinePool.Status.Ready = false
			v1beta1conditions.MarkFalse(machinePoolScope.OCIManagedMachinePool, infrav2exp.NodePoolReadyCondition, infrav2exp.NodePoolDeletionInProgress, clusterv1beta1.ConditionSeverityWarning, "")
			v1beta2conditions.Set(machinePoolScope.OCIManagedMachinePool, metav1.Condition{
				Type:   string(infrav2exp.NodePoolReadyCondition),
				Status: metav1.ConditionFalse,
				Reason: infrav2exp.NodePoolDeletionInProgress,
			})
			return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
		}
	}
}
