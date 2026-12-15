//go:build e2e

/*
Copyright (c) 2026 Oracle and/or its affiliates.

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

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	infrav2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type legacyAdmissionSample struct {
	Time                  time.Time `json:"time"`
	ValidWriteCompleted   bool      `json:"validWriteCompleted"`
	ValidWriteError       string    `json:"validWriteError,omitempty"`
	InvalidWriteCompleted bool      `json:"invalidWriteCompleted"`
	InvalidWriteError     string    `json:"invalidWriteError,omitempty"`
	RejectedByValidator   bool      `json:"rejectedByValidator"`
}

func (s legacyAdmissionSample) interrupted() bool {
	return s.ValidWriteError != "" || (s.InvalidWriteCompleted && !s.RejectedByValidator)
}

func observeLegacyAdmissionDuringUpgrade(ctx SpecContext, writer client.Writer, namespace, artifacts string, intervals []interface{}, upgrade func()) {
	checkAdmission := func(stage string) {
		Eventually(func(g Gomega) {
			sample := probeLegacyAdmission(ctx, writer, namespace)
			g.Expect(sample.ValidWriteCompleted).To(BeTrue())
			g.Expect(sample.ValidWriteError).To(BeEmpty())
			g.Expect(sample.RejectedByValidator).To(BeTrue(), "validator result: %q", sample.InvalidWriteError)
		}, intervals...).Should(Succeed(), "legacy admission %s CAPOCI upgrade", stage)
	}
	checkAdmission("before")

	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	done := make(chan []legacyAdmissionSample, 1)
	go func() {
		done <- sampleLegacyAdmission(probeCtx, stop, writer, namespace)
	}()
	var samples []legacyAdmissionSample
	collected := false
	defer func() {
		if !collected {
			cancel()
			samples = <-done
		}
		data, err := json.MarshalIndent(samples, "", "  ")
		Expect(err).NotTo(HaveOccurred())
		path := filepath.Join(artifacts, "legacy-admission-during-upgrade.json")
		Expect(os.WriteFile(path, data, 0600)).To(Succeed())
		interruptions := 0
		for _, sample := range samples {
			if sample.interrupted() {
				interruptions++
			}
		}
		Logf("Legacy admission during upgrade: %d of %d samples interrupted. See %s", interruptions, len(samples), path)
	}()
	upgrade()
	// Finish any requests already in progress under their per-request timeouts.
	close(stop)
	samples = <-done
	collected = true
	Expect(samples).To(ContainElement(And(HaveField("ValidWriteCompleted", true), HaveField("InvalidWriteCompleted", true))),
		"expected at least one complete admission probe during the upgrade")
	checkAdmission("after")
}

func sampleLegacyAdmission(ctx context.Context, stop <-chan struct{}, writer client.Writer, namespace string) []legacyAdmissionSample {
	samples := []legacyAdmissionSample{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return samples
		case <-stop:
			return samples
		default:
		}
		sample := probeLegacyAdmission(ctx, writer, namespace)
		if sample.ValidWriteCompleted || sample.InvalidWriteCompleted {
			samples = append(samples, sample)
		}
		select {
		case <-ctx.Done():
			return samples
		case <-stop:
			return samples
		case <-ticker.C:
		}
	}
}

func probeLegacyAdmission(ctx context.Context, writer client.Writer, namespace string) legacyAdmissionSample {
	create := func(name, imageID string) (bool, error) {
		if ctx.Err() != nil {
			return false, nil
		}
		requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		template := &infrav2.OCIMachineTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		}
		template.Spec.Template.Spec.Shape = "VM.Standard.E4.Flex"
		template.Spec.Template.Spec.ImageId = imageID
		err := writer.Create(requestCtx, template, client.DryRunAll)
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return false, nil
		}
		return true, err
	}

	sample := legacyAdmissionSample{Time: time.Now().UTC()}
	validCompleted, err := create("upgrade-admission-valid", "")
	sample.ValidWriteCompleted = validCompleted
	if err != nil {
		sample.ValidWriteError = err.Error()
	}
	// The schema accepts a string for imageId. CAPOCI's validator checks OCID syntax.
	invalidCompleted, err := create("upgrade-admission-invalid", "not-an-ocid")
	sample.InvalidWriteCompleted = invalidCompleted
	if err != nil {
		sample.InvalidWriteError = err.Error()
		sample.RejectedByValidator = strings.Contains(err.Error(), "validation.ocimachinetemplate.infrastructure.cluster.x-k8s.io") &&
			strings.Contains(err.Error(), "spec.template.spec.imageId")
	}
	return sample
}

func TestLegacyAdmissionSamplingKeepsCompletedFailures(t *testing.T) {
	for _, tc := range []struct {
		name           string
		cancelInFlight bool
	}{
		{name: "upgrade completes"},
		{name: "upgrade cancels", cancelInFlight: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stop := make(chan struct{})
			invalidStarted := make(chan struct{})
			finishInvalid := make(chan struct{})
			writer := admissionTestWriter{create: func(ctx context.Context, obj client.Object) error {
				if obj.GetName() == "upgrade-admission-valid" {
					return errors.New("admission unavailable")
				}
				close(invalidStarted)
				select {
				case <-finishInvalid:
					return errors.New(`admission webhook "validation.ocimachinetemplate.infrastructure.cluster.x-k8s.io" denied the request: spec.template.spec.imageId is invalid`)
				case <-ctx.Done():
					return ctx.Err()
				}
			}}
			done := make(chan []legacyAdmissionSample, 1)
			go func() {
				done <- sampleLegacyAdmission(ctx, stop, writer, "test")
			}()
			select {
			case <-invalidStarted:
			case <-ctx.Done():
				t.Fatal("invalid dry-run request did not start")
			}
			if tc.cancelInFlight {
				cancel()
			} else {
				close(stop)
				close(finishInvalid)
			}
			select {
			case samples := <-done:
				if len(samples) != 1 {
					t.Fatalf("got %d samples, want 1", len(samples))
				}
				sample := samples[0]
				if !sample.ValidWriteCompleted || sample.ValidWriteError != "admission unavailable" || !sample.interrupted() {
					t.Fatalf("completed write failure was lost: %+v", sample)
				}
				wantInvalidResult := !tc.cancelInFlight
				if sample.InvalidWriteCompleted != wantInvalidResult || sample.RejectedByValidator != wantInvalidResult {
					t.Fatalf("unexpected invalid write result: %+v", sample)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("admission sampler did not stop")
			}
		})
	}
}

type admissionTestWriter struct {
	client.Writer
	create func(context.Context, client.Object) error
}

func (w admissionTestWriter) Create(ctx context.Context, obj client.Object, _ ...client.CreateOption) error {
	return w.create(ctx, obj)
}
