package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
)

// ProfileStore holds the public GitHub identity used to label users.
type ProfileStore interface {
	// Record stores the login for a GitHub user key; invalid values are ignored.
	Record(user, login string)
	// Login returns the stored login, or "" when absent or inconsistent.
	Login(user string) string
	// FindByLogin matches a login case-insensitively and fails if it is ambiguous.
	FindByLogin(login string) (user string, found bool, err error)
}

// FileProfiles keeps profiles under <root>/users/<user>/profile.json.
type FileProfiles struct{ root string }

func NewFileProfiles(root string) *FileProfiles { return &FileProfiles{root: root} }

func (p *FileProfiles) Record(user, login string) { RecordLogin(p.root, user, login) }
func (p *FileProfiles) Login(user string) string  { return ReadLogin(p.root, user) }
func (p *FileProfiles) FindByLogin(login string) (string, bool, error) {
	return FindUserByLogin(p.root, login)
}

var ProfileGVR = v1alpha1.UserProfileResource

const profileTimeout = 15 * time.Second

// CRDProfiles keeps one UserProfile resource per GitHub user key.
type CRDProfiles struct {
	client    dynamic.Interface
	namespace string
}

func NewCRDProfiles(client dynamic.Interface, namespace string) *CRDProfiles {
	return &CRDProfiles{client: client, namespace: namespace}
}

func (p *CRDProfiles) resource() dynamic.ResourceInterface {
	return p.client.Resource(ProfileGVR).Namespace(p.namespace)
}

func profileObjectName(user string) string { return "profile-" + user }

func decodeProfile(obj *unstructured.Unstructured) (v1alpha1.UserProfileSpec, error) {
	var profile v1alpha1.UserProfileSpec
	raw, err := json.Marshal(obj.Object["spec"])
	if err == nil {
		err = json.Unmarshal(raw, &profile)
	}
	return profile, err
}

func (p *CRDProfiles) Login(user string) string {
	id, ok := githubID(user)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	obj, err := p.resource().Get(ctx, profileObjectName(user), metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			log.Printf("read profile for %s: %v", user, err)
		}
		return ""
	}
	profile, err := decodeProfile(obj)
	if err != nil || profile.ID != id || !githubLogin.MatchString(profile.Login) {
		return ""
	}
	return profile.Login
}

func (p *CRDProfiles) Record(user, login string) {
	id, ok := githubID(user)
	if !ok || !githubLogin.MatchString(login) || p.Login(user) == login {
		return
	}
	content := map[string]any{"id": int64(id), "login": login}
	err := retry.OnError(retry.DefaultRetry, func(err error) bool {
		return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err)
	}, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
		defer cancel()
		obj, err := p.resource().Get(ctx, profileObjectName(user), metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			obj = &unstructured.Unstructured{Object: map[string]any{"spec": content}}
			obj.SetAPIVersion(v1alpha1.GroupName + "/" + v1alpha1.Version)
			obj.SetKind("UserProfile")
			obj.SetName(profileObjectName(user))
			obj.SetNamespace(p.namespace)
			_, err = p.resource().Create(ctx, obj, metav1.CreateOptions{})
			return err
		}
		if err != nil {
			return err
		}
		obj.Object["spec"] = content
		_, err = p.resource().Update(ctx, obj, metav1.UpdateOptions{})
		return err
	})
	if err != nil {
		log.Printf("record login: unable to save profile for %s: %v", user, err)
	}
}

func (p *CRDProfiles) FindByLogin(login string) (string, bool, error) {
	if !githubLogin.MatchString(login) {
		return "", false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	list, err := p.resource().List(ctx, metav1.ListOptions{})
	if err != nil {
		return "", false, fmt.Errorf("list profiles: %w", err)
	}
	var found string
	for i := range list.Items {
		name := list.Items[i].GetName()
		user := strings.TrimPrefix(name, "profile-")
		if user == name || !userDirectory.MatchString(user) {
			continue
		}
		profile, err := decodeProfile(&list.Items[i])
		if err != nil || !strings.EqualFold(p.validLogin(user, profile), login) {
			continue
		}
		if found != "" {
			return "", false, fmt.Errorf("multiple users match GitHub login %q", login)
		}
		found = user
	}
	return found, found != "", nil
}

func (p *CRDProfiles) validLogin(user string, profile v1alpha1.UserProfileSpec) string {
	if id, ok := githubID(user); !ok || profile.ID != id || !githubLogin.MatchString(profile.Login) {
		return ""
	}
	return profile.Login
}

var (
	_ ProfileStore = (*FileProfiles)(nil)
	_ ProfileStore = (*CRDProfiles)(nil)
)
