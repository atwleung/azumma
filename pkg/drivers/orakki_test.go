package drivers

import (
	"io/ioutil"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrakkiPodObject(t *testing.T) {
	config := []byte(`apiVersion: v1
kind: Config
clusters:
- name: test
  cluster:
    server: https://127.0.0.1:65535
contexts:
- name: test
  context:
    cluster: test
    user: test
current-context: test
users:
- name: test
  user: {}
`)

	f, err := ioutil.TempFile("", "orakki-kubeconfig-*")
	require.NoError(t, err)
	defer os.Remove(f.Name())

	_, err = f.Write(config)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	orakkiImage := "registry.gitlab.com/oraksil/orakki:latest"
	gipanImage := "registry.gitlab.com/oraksil/gipan:latest"
	drv, err := NewK8SOrakkiDriver(
		f.Name(),
		"",
		"",
		"",
		orakkiImage,
		gipanImage,
		"",
		"",
		"",
		"",
		60,
		20,
		600,
		800,
		1536,
		"",
		"",
		"",
	)
	require.NoError(t, err)
	require.NotNil(t, drv)
	assert.Equal(t, "orakki", drv.baseAppName)

	po := drv.createOrakkiPod(drv.baseAppName, "dino")
	assert.True(t, strings.HasPrefix(po.ObjectMeta.Name, drv.baseAppName))
	assert.Equal(t, drv.namespace, po.Namespace)

	// orakkiId, err := drv.RunInstance("abcd")
	// assert.Nil(t, err)
	// assert.True(t, strings.HasPrefix(orakkiId, "orakki-"))

	// err = drv.DeleteInstance(orakkiId)
	// assert.Nil(t, err)
}
