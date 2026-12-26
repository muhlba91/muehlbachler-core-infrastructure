package cloudinit

import (
	"github.com/pulumi/pulumi-command/sdk/go/command/remote"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/muhlba91/muehlbachler-core-infrastructure/pkg/util/install"
)

// Disable turns cloud-init off on the remote server via SSH once its first run has finished.
// ctx: Pulumi context.
// sshIPv4: The IPv4 address of the server to connect to via SSH.
// privateKeyPem: The private key in PEM format to use for SSH authentication.
// dependsOn: Pulumi resource option to specify dependencies.
func Disable(
	ctx *pulumi.Context,
	sshIPv4 pulumi.StringOutput,
	privateKeyPem pulumi.StringOutput,
	dependsOn pulumi.ResourceOrInvokeOption,
) {
	conn := &remote.ConnectionArgs{
		Host:       sshIPv4,
		PrivateKey: privateKeyPem,
		User:       pulumi.String("root"),
	}

	install.Postinstall(ctx, "cloud-init", pulumi.Array{}, conn, dependsOn)
}
