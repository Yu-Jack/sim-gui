package store

import "github.com/Yu-Jack/sim-gui/pkg/server/model"

type Storage interface {
	CreateWorkspace(workspace model.Workspace) error
	ListWorkspaces() ([]model.Workspace, error)
	GetWorkspace(name string) (*model.Workspace, error)
	UpdateWorkspace(workspace model.Workspace) error
	MutateWorkspace(name string, fn func(*model.Workspace) error) error
	DeleteWorkspace(name string) error
}
