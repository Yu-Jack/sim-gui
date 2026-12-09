package simruntime

import (
	"context"
	"fmt"
	"reflect"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var simulatorRouteResource = schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "ingressroutetcps"}

func (k *Kubernetes) simulatorHostname(name string) string {
	return k.objectName(name) + "." + k.config.SimulatorDomain
}

func (k *Kubernetes) simulatorRoute(name, bundle string) *unstructured.Unstructured {
	objectName := k.objectName(name)
	route := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "traefik.io/v1alpha1",
		"kind":       "IngressRouteTCP",
		"spec": map[string]interface{}{
			"entryPoints": []interface{}{k.config.SimulatorEntryPoint},
			"routes": []interface{}{map[string]interface{}{
				"match": fmt.Sprintf("HostSNI(`%s`)", k.simulatorHostname(name)),
				"services": []interface{}{map[string]interface{}{
					"name": objectName, "port": int64(6443),
				}},
			}},
			"tls": map[string]interface{}{"passthrough": true},
		},
	}}
	route.SetName(objectName)
	route.SetNamespace(k.config.Namespace)
	route.SetLabels(k.labels(name))
	route.SetAnnotations(map[string]string{
		claimAnnotation: k.config.ClaimName, bundleAnnotation: bundle,
		"kubernetes.io/ingress.class": k.config.SimulatorIngressClass,
	})
	return route
}

func (k *Kubernetes) validateSimulatorRoute(route *unstructured.Unstructured, name, bundle string) error {
	if err := k.checkOwnership(route.GetLabels(), route.GetAnnotations(), name); err != nil {
		return err
	}
	if route.GetAnnotations()[bundleAnnotation] != bundle {
		return fmt.Errorf("simulator route %s belongs to a different bundle", route.GetName())
	}
	if route.GetAnnotations()["kubernetes.io/ingress.class"] != k.config.SimulatorIngressClass {
		return fmt.Errorf("simulator route %s has an invalid ingress class", route.GetName())
	}
	if !reflect.DeepEqual(route.Object["spec"], k.simulatorRoute(name, bundle).Object["spec"]) {
		return fmt.Errorf("simulator route %s has an invalid configuration", route.GetName())
	}
	return nil
}

func (k *Kubernetes) checkSimulatorRoute(ctx context.Context, name, bundle string) error {
	route, err := k.routes.Resource(simulatorRouteResource).Namespace(k.config.Namespace).Get(ctx, k.objectName(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get simulator route: %w", err)
	}
	return k.validateSimulatorRoute(route, name, bundle)
}

func (k *Kubernetes) ensureSimulatorRoute(ctx context.Context, name, bundle string) error {
	routes := k.routes.Resource(simulatorRouteResource).Namespace(k.config.Namespace)
	_, err := routes.Create(ctx, k.simulatorRoute(name, bundle), metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		return k.checkSimulatorRoute(ctx, name, bundle)
	}
	if err != nil {
		return fmt.Errorf("create simulator route: %w", err)
	}
	return nil
}

func (k *Kubernetes) validateSimulatorService(service *corev1.Service, name string) error {
	if service.Spec.Type != corev1.ServiceTypeClusterIP ||
		service.Spec.Selector[managedByLabel] != "sim-gui" ||
		service.Spec.Selector[instanceLabel] != k.objectName(name) ||
		len(service.Spec.Ports) != 1 || service.Spec.Ports[0].Name != "api" ||
		service.Spec.Ports[0].Port != 6443 || service.Spec.Ports[0].TargetPort.IntVal != 6443 ||
		service.Spec.Ports[0].Protocol != corev1.ProtocolTCP {
		return fmt.Errorf("simulator service %s has an invalid type, selector or port", service.Name)
	}
	return nil
}
