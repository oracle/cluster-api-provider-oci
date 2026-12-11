/*
 Copyright (c) 2023 Oracle and/or its affiliates.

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

package v1beta1

import (
	"testing"

	. "github.com/onsi/gomega"
	"github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	next "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/apitesting/fuzzer"
	"k8s.io/apimachinery/pkg/runtime"
	runtimeserializer "k8s.io/apimachinery/pkg/runtime/serializer"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/randfill"
)

func fuzzFuncs(_ runtimeserializer.CodecFactory) []interface{} {
	return append([]interface{}{
		OCIMachinePoolFuzzer,
		OCIMachinePoolHubFuzzer,
	}, bridgeFuzzers()...)
}

func sampleExtendedMetadata() map[string]apiextensionsv1.JSON {
	return map[string]apiextensionsv1.JSON{
		"cilium-primary-vnic": {Raw: []byte(`{"ip-count":32,"cidr-blocks":["10.0.0.0/24"]}`)},
		"simple-key":          {Raw: []byte(`"string-value"`)},
	}
}

func OCIMachinePoolFuzzer(obj *OCIMachinePool, c randfill.Continue) {
	c.FillNoCustom(obj)
	// nil fields which have been removed so that tests dont fail
	if obj.Spec.InstanceConfiguration.InstanceVnicConfiguration != nil {
		obj.Spec.InstanceConfiguration.InstanceVnicConfiguration.NSGId = nil
		obj.Spec.InstanceConfiguration.InstanceVnicConfiguration.SubnetId = nil
	}
	// Replace fuzzed bytes with valid JSON so the roundtrip works
	obj.Spec.InstanceConfiguration.ExtendedMetadata = sampleExtendedMetadata()
}

func OCIMachinePoolHubFuzzer(obj *next.OCIMachinePool, c randfill.Continue) {
	c.FillNoCustom(obj)
	// Replace fuzzed bytes with valid JSON so the roundtrip works
	obj.Spec.InstanceConfiguration.ExtendedMetadata = sampleExtendedMetadata()
}

func TestFuzzyConversion(t *testing.T) {
	g := NewWithT(t)
	scheme := runtime.NewScheme()
	g.Expect(AddToScheme(scheme)).To(Succeed())
	g.Expect(v1beta2.AddToScheme(scheme)).To(Succeed())
	g.Expect(next.AddToScheme(scheme)).To(Succeed())

	t.Run("for OCIMachinePool", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme:      scheme,
		Hub:         &next.OCIMachinePool{},
		Spoke:       &OCIMachinePool{},
		FuzzerFuncs: []fuzzer.FuzzerFuncs{fuzzFuncs},
	}))

	t.Run("for OCIManagedMachinePool", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme:      scheme,
		Hub:         &next.OCIManagedMachinePool{},
		Spoke:       &OCIManagedMachinePool{},
		FuzzerFuncs: []fuzzer.FuzzerFuncs{fuzzFuncs},
	}))

}
