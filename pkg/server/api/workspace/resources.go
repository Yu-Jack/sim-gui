package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func (h *Handler) handleGetResourceHistory(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Resource string `json:"resource"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	results, err := h.CollectResourceHistory(r.Context(), name, req.Resource)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (h *Handler) handleGetResourceYAML(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")
	resourceType := strings.TrimSpace(r.URL.Query().Get("type"))
	resourceName := strings.TrimSpace(r.URL.Query().Get("name"))
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))

	if resourceType == "" || resourceName == "" {
		http.Error(w, "type and name query parameters are required", http.StatusBadRequest)
		return
	}

	yamlContent, err := h.GetResourceYAML(r.Context(), name, versionID, resourceType, resourceName, namespace)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "not found") || strings.Contains(lower, "notfound") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"workspace":    name,
		"versionID":    versionID,
		"resourceType": resourceType,
		"name":         resourceName,
		"namespace":    namespace,
		"yaml":         yamlContent,
	})
}

func (h *Handler) handleGetNamespaces(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.URL.Query().Get("version")

	var (
		exec executor.Executor
		err  error
	)
	if versionID != "" {
		exec, err = h.GetExecutorContext(r.Context(), name, versionID)
	} else {
		exec, err = h.GetLatestAvailableExecutorContext(r.Context(), name)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	stdout, _, err := utils.ExecKubectl(exec, "get", "namespaces", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	namespaces := strings.Split(strings.TrimSpace(stdout), " ")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(namespaces)
}

func (h *Handler) handleGetResourceTypes(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	exec, err := h.GetLatestAvailableExecutorContext(r.Context(), name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	stdout, _, err := utils.ExecKubectl(exec, "api-resources", "--verbs=list", "-o", "name")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resources := strings.Split(strings.TrimSpace(stdout), "\n")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resources)
}

func (h *Handler) handleGetResources(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	namespace := r.URL.Query().Get("namespace")
	resourceType := r.URL.Query().Get("resourceType")
	keyword := r.URL.Query().Get("keyword")
	versionID := r.URL.Query().Get("version")

	if namespace == "" || resourceType == "" {
		http.Error(w, "namespace and resourceType are required", http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	resourceMap := make(map[string]bool)

	for _, v := range ws.Versions {
		if versionID != "" && v.ID != versionID {
			continue
		}

		if v.Type != model.VersionTypeRuntime {
			instanceName := fmt.Sprintf("%s-%s", name, v.ID)
			running, err := h.Runtime.Running(r.Context(), instanceName)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to check simulator %s: %v", instanceName, err), http.StatusInternalServerError)
				return
			}
			if !running {
				continue
			}
		}

		exec, err := h.GetExecutorContext(r.Context(), name, v.ID)
		if err != nil {
			continue
		}

		stdout, _, err := utils.ExecKubectl(exec, "get", resourceType, "-n", namespace, "-o", "jsonpath={.items[*].metadata.name}")
		if err != nil {
			continue
		}

		resources := strings.Split(strings.TrimSpace(stdout), " ")
		for _, res := range resources {
			if res != "" {
				resourceMap[res] = true
			}
		}
	}

	filtered := make([]string, 0)
	for res := range resourceMap {
		if keyword == "" || strings.Contains(res, keyword) {
			filtered = append(filtered, res)
		}
	}
	sort.Strings(filtered)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(filtered)
}
