package server

import (
	"testing"

	"github.com/stretchr/testify/require"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/cache"
)

func TestK8sInformerDeletionParity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wrap    func(any) any
		deletes bool
	}{
		{name: "direct", wrap: func(obj any) any { return obj }, deletes: true},
		{name: "tombstone", wrap: func(obj any) any {
			return cache.DeletedFinalStateUnknown{Key: "synthetic/game", Obj: obj}
		}, deletes: true},
		{name: "wrong_object_type", wrap: func(any) any {
			return cache.DeletedFinalStateUnknown{Key: "synthetic/game", Obj: &core.Pod{}}
		}},
		{name: "empty_object", wrap: func(any) any {
			return cache.DeletedFinalStateUnknown{Key: "synthetic/game"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("named", func(t *testing.T) {
				r := &MockedRoutesHandler{routes: map[string]string{"test.invalid": "synthetic-endpoint", "unrelated.invalid": "keep"}}
				if tc.deletes {
					r.On("RemoveMapping", "test.invalid").Return(true)
				}
				t.Cleanup(func() { r.AssertExpectations(t) })
				w := &K8sWatcher{routesHandler: r}
				svc := &core.Service{ObjectMeta: meta.ObjectMeta{Name: "game", Namespace: "synthetic", Annotations: map[string]string{AnnotationExternalServerName: "test.invalid"}}}
				w.handleDelete(tc.wrap(svc))
				_, exists := r.routes["test.invalid"]
				require.Equal(t, !tc.deletes, exists)
				require.Equal(t, "keep", r.routes["unrelated.invalid"])
			})
			t.Run("default", func(t *testing.T) {
				r := &MockedRoutesHandler{defaultBackend: "synthetic-endpoint"}
				if tc.deletes {
					r.On("RemoveDefaultRoute")
				}
				t.Cleanup(func() { r.AssertExpectations(t) })
				w := &K8sWatcher{routesHandler: r}
				svc := &core.Service{ObjectMeta: meta.ObjectMeta{Name: "game", Namespace: "synthetic", Annotations: map[string]string{AnnotationDefaultServer: "true"}}}
				w.handleDelete(tc.wrap(svc))
				require.Equal(t, tc.deletes, r.defaultBackend == "")
			})
			t.Run("stateful", func(t *testing.T) {
				key := types.NamespacedName{Namespace: "synthetic", Name: "game"}
				other := types.NamespacedName{Namespace: "control", Name: "game"}
				w := &K8sWatcher{mappings: map[types.NamespacedName]string{key: "instance", other: "control"}}
				sts := &apps.StatefulSet{ObjectMeta: meta.ObjectMeta{Name: "instance", Namespace: key.Namespace}, Spec: apps.StatefulSetSpec{ServiceName: key.Name}}
				w.handleDeleteStatefulSet()(tc.wrap(sts))
				_, exists := w.statefulSetForService(key.Namespace, key.Name)
				require.Equal(t, !tc.deletes, exists)
				require.Equal(t, "control", w.mappings[other])
			})
		})
	}
}
