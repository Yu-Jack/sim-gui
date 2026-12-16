// Package crd installs the sim-gui custom resource definitions at server
// start, so a new server version brings its CRD schema with it.
package crd

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensionsclient "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
)

// data holds the manifests produced by `make generate` from pkg/apis.
//
//go:embed data/*.yaml
var data embed.FS

const establishTimeout = 60 * time.Second

// Create creates or updates every embedded CRD and waits until the API server
// serves them. Objects of the CRDs are never touched.
func Create(ctx context.Context, cfg *rest.Config) error {
	client, err := apiextensionsclient.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("create apiextensions client: %w", err)
	}
	crds, err := load(data)
	if err != nil {
		return err
	}
	return apply(ctx, client, crds, true)
}

func load(files fs.FS) ([]*apiextensionsv1.CustomResourceDefinition, error) {
	names, err := fs.Glob(files, "data/*.yaml")
	if err != nil {
		return nil, err
	}
	var crds []*apiextensionsv1.CustomResourceDefinition
	for _, name := range names {
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		decoder := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(content), 4096)
		for {
			var crd apiextensionsv1.CustomResourceDefinition
			if err := decoder.Decode(&crd); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("decode %s: %w", name, err)
			}
			if crd.Name == "" {
				continue
			}
			crds = append(crds, &crd)
		}
	}
	if len(crds) == 0 {
		return nil, errors.New("no CRD manifests are embedded; run make generate")
	}
	return crds, nil
}

func apply(ctx context.Context, client apiextensionsclient.Interface, crds []*apiextensionsv1.CustomResourceDefinition, waitEstablished bool) error {
	api := client.ApiextensionsV1().CustomResourceDefinitions()
	for _, desired := range crds {
		current, err := api.Get(ctx, desired.Name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			_, err = api.Create(ctx, desired, metav1.CreateOptions{})
			if err != nil && !apierrors.IsAlreadyExists(err) {
				return fmt.Errorf("create CRD %s: %w", desired.Name, err)
			}
		case err != nil:
			return fmt.Errorf("get CRD %s: %w", desired.Name, err)
		default:
			next := current.DeepCopy()
			next.Spec = desired.Spec
			if next.Annotations == nil {
				next.Annotations = map[string]string{}
			}
			for k, v := range desired.Annotations {
				next.Annotations[k] = v
			}
			if apiequality.Semantic.DeepEqual(current.Spec, next.Spec) &&
				apiequality.Semantic.DeepEqual(current.Annotations, next.Annotations) {
				break
			}
			if _, err := api.Update(ctx, next, metav1.UpdateOptions{}); err != nil {
				return fmt.Errorf("update CRD %s: %w", desired.Name, err)
			}
		}
	}
	if !waitEstablished {
		return nil
	}
	for _, desired := range crds {
		if err := waitForEstablished(ctx, client, desired.Name); err != nil {
			return err
		}
	}
	return nil
}

func waitForEstablished(ctx context.Context, client apiextensionsclient.Interface, name string) error {
	err := wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, establishTimeout, true, func(ctx context.Context) (bool, error) {
		crd, err := client.ApiextensionsV1().CustomResourceDefinitions().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		for _, condition := range crd.Status.Conditions {
			if condition.Type == apiextensionsv1.Established && condition.Status == apiextensionsv1.ConditionTrue {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("wait for CRD %s to be established: %w", name, err)
	}
	return nil
}
