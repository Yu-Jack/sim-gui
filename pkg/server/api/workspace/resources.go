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

	results, err := h.CollectResourceHistory(name, req.Resource)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (h *Handler) handleGetNamespaces(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.URL.Query().Get("version")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var exec executor.Executor
	if versionID != "" {
		var err error
		exec, err = h.GetExecutor(name, versionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
	} else {
		var err error
		exec, err = utils.FindLatestAvailableExecutor(name, ws, h.Docker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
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
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	exec, err := utils.FindLatestAvailableExecutor(name, ws, h.Docker)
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
			containers, err := h.Docker.FindRunningContainer(instanceName)
			if err != nil || len(containers) == 0 {
				continue
			}
		}

		exec, err := h.GetExecutor(name, v.ID)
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
