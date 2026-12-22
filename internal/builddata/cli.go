package builddata

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func RunCLI(args []string, stdout, stderr io.Writer) int {
	settings := DefaultSettings()
	flags := flag.NewFlagSet("build-data", flag.ContinueOnError)
	flags.SetOutput(stderr)
	for _, option := range []struct {
		name  string
		value *string
	}{
		{"out", &settings.Out}, {"assets-root", &settings.AssetsRoot}, {"client-root", &settings.ClientRoot},
		{"assets-repo", &settings.AssetsRepo}, {"client-repo", &settings.ClientRepo}, {"ref", &settings.Ref},
		{"image-base", &settings.ImageBase}, {"image-tasks", &settings.ImageTasks}, {"generated-at", &settings.GeneratedAt},
		{"max-rows-per-page", &settings.MaxRowsPerPage}, {"portal-commit", &settings.PortalCommit},
		{"complete-originals-root", &settings.CompleteOriginalsRoot},
	} {
		flags.StringVar(option.value, option.name, *option.value, option.name)
	}
	flags.BoolVar(&settings.Check, "check", false, "compare without writing")
	flags.BoolVar(&settings.Strict, "strict", false, "reject warnings")
	flags.BoolVar(&settings.HydrateOriginals, "hydrate-originals", false, "hydrate content-addressed original images")
	requireSongs := false
	flags.BoolVar(&requireSongs, "require-complete-songs", false, "require captured song metadata")
	allowIncomplete := true
	flags.BoolVar(&allowIncomplete, "allow-incomplete-songs", true, "allow partial song metadata")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "error: 未知参数 %s\n", strings.Join(flags.Args(), " "))
		return 1
	}
	settings.AllowIncompleteSongs = allowIncomplete && !requireSongs
	if err := ValidateSettings(settings); err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	if settings.HydrateOriginals {
		if settings.Check {
			fmt.Fprintln(stderr, "error: --check 只读校验不能恢复原图")
			return 1
		}
		hydration := settings
		hydration.Ref = gitHeadOf(settings.AssetsRoot)
		if err := HydrateOriginals(hydration); err != nil {
			fmt.Fprintf(stderr, "error: %s\n", err)
			return 1
		}
	}
	var sink DocumentSink
	var staging string
	var err error
	if settings.Check {
		sink, err = newCompareSink(settings.Out)
	} else {
		staging, err = newOutputStaging(settings.Out)
		if err == nil {
			defer os.RemoveAll(staging)
			sink = newWritingSink(staging)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	output, err := BuildToSink(settings, sink)
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	for _, warning := range output.Warnings {
		fmt.Fprintf(stderr, "warn: %s\n", warning)
	}
	if settings.Strict && len(output.Warnings) > 0 {
		fmt.Fprintf(stderr, "error: --strict 下不允许警告（%d 条）\n", len(output.Warnings))
		return 1
	}
	for _, note := range output.Notes {
		fmt.Fprintf(stderr, "note: %s\n", note)
	}
	if settings.Check {
		drift := sink.(*compareSink).finish()
		for _, line := range drift {
			fmt.Fprintf(stderr, "drift: %s\n", line)
		}
		fmt.Fprintf(stdout, "检查 %d 个文件，漂移 %d 处\n", sink.Count(), len(drift))
		if len(drift) > 0 {
			return 2
		}
		return 0
	}
	if err := publishStagedOutput(settings.Out, staging); err != nil {
		fmt.Fprintf(stderr, "error: 产出替换失败 %s\n", err)
		return 1
	}
	totals := Obj(output.Portal["totals"])
	fmt.Fprintf(stdout, "写出 %d 个文件到 %s：%d 个 bundle / %d 行 / 已译 %d / 图片 %d\n", sink.Count(), settings.Out, Int(totals["bundles"]), Int(totals["total"]), Int(totals["translated"]), Int(Obj(output.Portal["image_statuses"])["all"]))
	return 0
}
func CompareOutput(root string, files map[string][]byte) ([]string, error) {
	sink, err := newCompareSink(root)
	if err != nil {
		return nil, err
	}
	for name, expected := range files {
		if err := sink.Put(name, expected); err != nil {
			return nil, err
		}
	}
	return sink.finish(), nil
}

var generatedAtField = regexp.MustCompile("\"generated_at\": \"[^\"]*\"")

func comparable(raw []byte, name string) []byte {
	if name == "portal.json" {
		return generatedAtField.ReplaceAll(raw, []byte("\"generated_at\": \"<ignored>\""))
	}
	return raw
}
func PublishOutput(root string, files map[string][]byte) error {
	staging, err := newOutputStaging(root)
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	sink := newWritingSink(staging)
	for relative, raw := range files {
		if err := sink.Put(relative, raw); err != nil {
			return err
		}
	}
	return publishStagedOutput(root, staging)
}

func newOutputStaging(root string) (string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(absolute)
	base := filepath.Base(absolute)
	if parent == absolute || base == "." {
		return "", fmt.Errorf("refuse filesystem-root output")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, base+".staging-")
}

func publishStagedOutput(root, staging string) error {
	// MkdirTemp keeps in-progress output private. Completed static data must
	// be traversable by the separate web-server account before publication.
	if err := os.Chmod(staging, 0o755); err != nil {
		return err
	}
	return publishStagedOutputRenaming(root, staging, os.Rename)
}

func publishStagedOutputRenaming(root, staging string, rename func(string, string) error) error {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	parent, base := filepath.Dir(absolute), filepath.Base(absolute)
	if parent == absolute || base == "." {
		return fmt.Errorf("refuse filesystem-root output")
	}
	previous, err := os.MkdirTemp(parent, base+".previous-")
	if err != nil {
		return err
	}
	if err := os.Remove(previous); err != nil {
		return err
	}
	hadPrevious := false
	if _, err := os.Lstat(absolute); err == nil {
		if err := rename(absolute, previous); err != nil {
			return err
		}
		hadPrevious = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := rename(staging, absolute); err != nil {
		if hadPrevious {
			if restoreErr := rename(previous, absolute); restoreErr != nil {
				return fmt.Errorf("%w; restoration failed: %v", err, restoreErr)
			}
		}
		return err
	}
	if hadPrevious {
		return os.RemoveAll(previous)
	}
	return nil
}
