package builddata

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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
	output, err := Build(settings)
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
		drift, err := CompareOutput(settings.Out, output.Files)
		if err != nil {
			fmt.Fprintf(stderr, "error: %s\n", err)
			return 1
		}
		for _, line := range drift {
			fmt.Fprintf(stderr, "drift: %s\n", line)
		}
		fmt.Fprintf(stdout, "检查 %d 个文件，漂移 %d 处\n", len(output.Files), len(drift))
		if len(drift) > 0 {
			return 2
		}
		return 0
	}
	if err := PublishOutput(settings.Out, output.Files); err != nil {
		fmt.Fprintf(stderr, "error: 产出替换失败 %s\n", err)
		return 1
	}
	totals := Obj(output.Portal["totals"])
	fmt.Fprintf(stdout, "写出 %d 个文件到 %s：%d 个 bundle / %d 行 / 已译 %d / 图片 %d\n", len(output.Files), settings.Out, Int(totals["bundles"]), Int(totals["total"]), Int(totals["translated"]), Int(Obj(output.Portal["image_statuses"])["all"]))
	return 0
}
func CompareOutput(root string, files map[string][]byte) ([]string, error) {
	onDisk := map[string]string{}
	if _, err := os.Stat(root); err == nil {
		err = filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
				relative, err := filepath.Rel(root, p)
				if err != nil {
					return err
				}
				onDisk[filepath.ToSlash(relative)] = p
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	drift := []string{}
	for name, expected := range files {
		p, ok := onDisk[name]
		if !ok {
			drift = append(drift, "缺失 "+name)
			continue
		}
		actual, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(comparable(actual, name), comparable(expected, name)) {
			drift = append(drift, "内容不同 "+name)
		}
		delete(onDisk, name)
	}
	for name := range onDisk {
		drift = append(drift, "多余 "+name)
	}
	sort.Strings(drift)
	return drift, nil
}

var generatedAtField = regexp.MustCompile("\"generated_at\": \"[^\"]*\"")

func comparable(raw []byte, name string) []byte {
	if name == "portal.json" {
		return generatedAtField.ReplaceAll(raw, []byte("\"generated_at\": \"<ignored>\""))
	}
	return raw
}
func PublishOutput(root string, files map[string][]byte) error {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	parent := filepath.Dir(absolute)
	base := filepath.Base(absolute)
	if parent == absolute || base == "." {
		return fmt.Errorf("refuse filesystem-root output")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(parent, base+".staging-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for relative, raw := range files {
		clean := filepath.Clean(filepath.FromSlash(relative))
		if clean == "." || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" ||
			strings.ContainsRune(clean, 0) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe output %s", relative)
		}
		p := filepath.Join(staging, clean)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			return err
		}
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
		if err := os.Rename(absolute, previous); err != nil {
			return err
		}
		hadPrevious = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(staging, absolute); err != nil {
		if hadPrevious {
			if restoreErr := os.Rename(previous, absolute); restoreErr != nil {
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
