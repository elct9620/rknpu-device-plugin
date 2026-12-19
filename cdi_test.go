package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	cdi "tags.cncf.io/container-device-interface/specs-go"
)

// nodeOwnedByGroup creates a stand-in for a device node owned by a non-root group.
func nodeOwnedByGroup(t *testing.T, dir, name string) (string, uint32) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o660); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	gid := info.Sys().(*syscall.Stat_t).Gid
	if gid == 0 {
		// Running as root, as in a container: give it the video group of Debian.
		gid = 44
		if err := os.Chown(path, 0, int(gid)); err != nil {
			t.Fatal(err)
		}
	}
	return path, gid
}

func TestWriteCDISpecAddsTheNodesGroup(t *testing.T) {
	dir := t.TempDir()
	card, gid := nodeOwnedByGroup(t, dir, "card1")
	render, _ := nodeOwnedByGroup(t, dir, "renderD129")

	if err := WriteCDISpec(dir, []string{card, render}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, cdiSpecFile))
	if err != nil {
		t.Fatal(err)
	}
	var spec cdi.Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	if err := cdi.ValidateVersion(&spec); err != nil {
		t.Fatal(err)
	}

	if spec.Kind+"="+spec.Devices[0].Name != cdiDeviceName {
		t.Fatalf("spec names %s=%s, want %s", spec.Kind, spec.Devices[0].Name, cdiDeviceName)
	}
	if gids := spec.Devices[0].ContainerEdits.AdditionalGIDs; !slices.Equal(gids, []uint32{gid}) {
		t.Fatalf("additional gids %v, want [%d]", gids, gid)
	}
	if spec.Devices[0].ContainerEdits.DeviceNodes != nil {
		t.Fatal("device nodes belong to Allocate's DeviceSpec, not the CDI spec")
	}

	leftovers, _ := filepath.Glob(filepath.Join(dir, ".rknpu-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestWriteCDISpecRemovesUnfinishedWrites(t *testing.T) {
	dir := t.TempDir()
	card, _ := nodeOwnedByGroup(t, dir, "card1")
	leftover := filepath.Join(dir, ".rknpu-123.tmp")
	if err := os.WriteFile(leftover, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := WriteCDISpec(dir, []string{card}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatal("unfinished write should be removed")
	}
}

func TestWriteCDISpecRefusesMissingDirectory(t *testing.T) {
	card, _ := nodeOwnedByGroup(t, t.TempDir(), "card1")
	dir := filepath.Join(t.TempDir(), "cdi")

	if err := WriteCDISpec(dir, []string{card}); err == nil {
		t.Fatal("expected an error for a missing spec directory")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("spec directory should not be created")
	}
}

func TestWriteCDISpecRefusesRootOwnedNodes(t *testing.T) {
	dir := t.TempDir()

	// /dev/null belongs to the root group on Linux and macOS.
	if err := WriteCDISpec(dir, []string{"/dev/null"}); err == nil {
		t.Fatal("expected an error when no group but root owns the nodes")
	}
	if _, err := os.Stat(filepath.Join(dir, cdiSpecFile)); !os.IsNotExist(err) {
		t.Fatal("no spec should be written")
	}
}
