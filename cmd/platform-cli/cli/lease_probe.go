package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

var leaseRepriceInitShapeCmd = &cobra.Command{
	Use:   "reprice-init-shape youpin <commodityId>",
	Short: "Read-only field layout of the reprice init response for one commodity",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		token, err := resolveToken(cmd, args[0])
		if err != nil {
			return err
		}
		client, err := createClient(args[0], token)
		if err != nil {
			return err
		}
		probe, ok := client.(interface {
			RepriceInitShape(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持调价初始化字段检查")
		}
		shape, err := probe.RepriceInitShape(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
			if configProbe, ok := client.(interface {
				ZeroCDRentConfig(context.Context, string) (string, error)
			}); ok {
				if config, cerr := configProbe.ZeroCDRentConfig(cmd.Context(), args[1]); cerr == nil {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "zeroCDRentConfigMap[%s]=%s\n", args[1], config)
				}
			}
		}
		return err
	},
}

func init() { leaseCmd.AddCommand(leaseRepriceInitShapeCmd) }

var leaseInitCandidatesCmd = &cobra.Command{
	Use:   "init-candidates youpin <assetId>",
	Short: "Read-only probe of whitelisted listing-init endpoints for one asset",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		token, err := resolveToken(cmd, args[0])
		if err != nil {
			return err
		}
		client, err := createClient(args[0], token)
		if err != nil {
			return err
		}
		probe, ok := client.(interface {
			ListingInitCandidateShapes(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持上架初始化字段检查")
		}
		shape, err := probe.ListingInitCandidateShapes(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

func init() { leaseCmd.AddCommand(leaseInitCandidatesCmd) }
