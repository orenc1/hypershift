package machineapprover

import (
	"crypto/tls"
	"fmt"
	"strconv"
	"strings"

	"github.com/blang/semver"
	"github.com/openshift/hypershift/support/config"
	component "github.com/openshift/hypershift/support/controlplane-component"
	"github.com/openshift/hypershift/support/podspec"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
)

func adaptDeployment(cpContext component.WorkloadContext, deployment *appsv1.Deployment) error {
	hcp := cpContext.HCP

	profile := hcp.Spec.Configuration.GetTLSSecurityProfile()
	tlsArgs, err := config.TLSArgs(profile)
	if err != nil {
		return err
	}

	payloadVersion, err := semver.Parse(cpContext.ReleaseImageProvider.Version())
	if err != nil {
		return fmt.Errorf("failed to parse release image version: %w", err)
	}

	applyTLSGroups := false
	if config.VersionSupportsTLSGroups(payloadVersion) {
		applyTLSGroups, err = config.TLSGroupsFeatureGateEnabled(
			cpContext.Context, cpContext.Client, cpContext.HCP.Namespace,
		)
		if err != nil {
			return fmt.Errorf("failed to check TLS groups feature gate: %w", err)
		}
	}

	curveIDs := []tls.CurveID{}
	if applyTLSGroups {
		curveIDs, err = config.CurvePreferences(cpContext, profile)
		if err != nil {
			return err
		}
	}
	if len(curveIDs) > 0 {
		curvePreferences := make([]string, 0, len(curveIDs))
		for _, curveID := range curveIDs {
			curvePreferences = append(curvePreferences, strconv.Itoa(int(curveID)))
		}
		tlsArgs = append(tlsArgs, fmt.Sprintf("--tls-curve-preferences=%s", strings.Join(curvePreferences, ",")))
	}

	podspec.UpdateContainer(ComponentName, deployment.Spec.Template.Spec.Containers, func(c *corev1.Container) {
		c.Args = append(c.Args, fmt.Sprintf("--machine-namespace=%s", hcp.Namespace))

		if len(tlsArgs) > 0 {
			c.Args = append(c.Args, tlsArgs...)
		}
	})

	return nil
}
