package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRouteUsesExactMeasurement(t *testing.T) {
	old := dataDirOverride
	dataDirOverride = t.TempDir()
	t.Cleanup(func() { dataDirOverride = old })
	dir := dataDirOverride
	class := MachineClass()
	if class == "ref-vm-1.5cpu-6gib" {
		t.Fatal("default class claimed a lab machine")
	}
	cert := Certificate{Kernel: "dot", Workload: "1000 elements", MachineClass: class,
		KernelMedianMs: 1, ControlMedianMs: 2, Ratio: 2}
	other := cert
	other.Workload = "2000 elements"
	store := &CertStore{Certificates: []Certificate{other, cert}}
	cal := &Calibration{MachineClass: class, Wins: map[string]bool{"dot": true},
		Workloads: map[string]string{"dot": cert.Workload}}
	router, err := NewRouter(store, cal)
	if err != nil {
		t.Fatal(err)
	}
	check := func(workload string, want bool) {
		t.Helper()
		if d := router.Decide("dot", workload); d.Routed != want {
			t.Fatalf("route for %q = %+v, want %v", workload, d, want)
		}
	}
	check(cert.Workload, true)
	check("unmeasured", false)
	check(other.Workload, false)
	cal.MachineClass = "another-machine"
	check(cert.Workload, false)
	cal.MachineClass = class
	delete(cal.Workloads, "dot")
	check(cert.Workload, false)
	cal.Workloads["dot"] = cert.Workload
	if err := SaveCalibration(cal); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "override.json"), []byte(`{"certificates":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.CertificatesPath = filepath.Join(dir, "override.json")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 10; i++ {
			router.Decide("dot", cert.Workload)
		}
	}()
	err = router.Reload(cfg)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	check(cert.Workload, false)
}

func TestMeasuredLossCannotRouteAfterRounding(t *testing.T) {
	c := Certificate{KernelMedianMs: 1, ControlMedianMs: 0.99, Ratio: 1.01}
	if c.Valid() {
		t.Error("a reported win contradicted by the actual medians was accepted")
	}
}
