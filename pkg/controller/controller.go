package controller

import (
	"context"
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/rancher/wrangler/v3/pkg/generic"
	"github.com/rancher/wrangler/v3/pkg/schemes"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/rest"
)

func init() {
	utilruntime.Must(schemes.Register(v1alpha1.AddToScheme))
}

func Run(ctx context.Context, config *rest.Config, namespace, dataDir string, importJob func(context.Context, string, string) error) error {
	factory, err := generic.NewFactoryFromConfigWithOptions(config, &generic.FactoryOptions{Namespace: namespace})
	if err != nil {
		return fmt.Errorf("create controller factory: %w", err)
	}
	shared := factory.ControllerFactory()
	gvk := v1alpha1.SchemeGroupVersion.WithKind("UploadSession")
	uploads := generic.NewController[*v1alpha1.UploadSession, *v1alpha1.UploadSessionList](gvk, v1alpha1.UploadSessionResource.Resource, true, shared)
	NewUpload(uploads, namespace, dataDir, importJob).Register(ctx)
	// Starting the individual controller avoids Lasso's factory health check,
	// which does not stop retrying when its context is canceled.
	if err := shared.ForResourceKind(v1alpha1.UploadSessionResource, gvk.Kind, true).Start(ctx, 1); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("start upload controller: %w", err)
	}
	<-ctx.Done()
	return nil
}
