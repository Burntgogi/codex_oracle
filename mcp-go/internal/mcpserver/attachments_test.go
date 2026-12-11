package mcpserver_test

import (
	"archive/zip"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"codex_oracle/internal/browser"
	"codex_oracle/internal/mcpserver"
	"codex_oracle/internal/session"
)

func TestConsultLegacyAttachmentsArePrivateAndRemoved(t *testing.T) {
	for _, tc := range []struct {
		mode string
		ext  string
	}{
		{mode: "zip", ext: ".zip"},
		{mode: "text", ext: ".md"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			for _, fail := range []bool{false, true} {
				outcome := "success"
				if fail {
					outcome = "runner-error"
				}
				t.Run(outcome, func(t *testing.T) {
					t.Setenv("ORACLE_ENABLE_LEGACY_CDP", "1")
					t.Setenv("ORACLE_SESSION_CONTENT_MODE", "full")
					tempDir := attachmentTempDir(t)
					root, home := t.TempDir(), t.TempDir()
					const prompt = "review private context"
					content := strings.Repeat("private file content\n", 4000)
					writeWorkspaceRootFile(t, filepath.Join(root, "plan.md"), content)
					runner := &recordingRunner{inspect: func(request browser.Request) error {
						if len(request.AttachmentPaths) != 1 || request.BundleText != prompt {
							t.Fatalf("expected one attachment and the original prompt")
						}
						path := request.AttachmentPaths[0]
						if filepath.Ext(path) != tc.ext {
							t.Fatalf("attachment path = %q, want %s", path, tc.ext)
						}
						assertPrivateAttachment(t, path)
						if tc.mode == "zip" {
							archive, err := zip.OpenReader(path)
							if err != nil {
								t.Fatal(err)
							}
							defer archive.Close()
							data, err := archive.Open("plan.md")
							if err != nil {
								t.Fatal(err)
							}
							defer data.Close()
							// The separate bundle tests check ZIP content round trips.
						} else {
							data, err := os.ReadFile(path)
							if err != nil || !strings.Contains(string(data), prompt) || !strings.Contains(string(data), content) {
								t.Fatalf("temporary text attachment is missing prompt or file content: %v", err)
							}
						}
						if fail {
							return errors.New("simulated upload failure")
						}
						return nil
					}}
					store := session.NewStore(home)
					server := mcpserver.New(mcpserver.Options{CWD: root, Store: store, BrowserRunner: runner})
					args := map[string]any{"preset": "chatgpt-pro-heavy", "prompt": prompt, "files": []string{"plan.md"}}
					if tc.mode == "zip" {
						args["browserAttachments"] = "always"
					}
					payload := workspaceRootCall(t, server, "consult", args)
					if payload.IsError != fail {
						t.Fatalf("consult result = %+v", payload)
					}
					path := runner.request.AttachmentPaths[0]
					if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("attachment directory still exists: %v", err)
					}
					assertAttachmentDirEmpty(t, tempDir)
					if _, err := os.Stat(filepath.Join(home, "artifacts", "bundles")); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("persistent bundle directory exists: %v", err)
					}
					sessions, err := store.List(session.ListOptions{IncludeAll: true})
					if err != nil || len(sessions) != 1 {
						t.Fatalf("list sessions = %v, %v", sessions, err)
					}
					detail, err := store.ReadDetail(sessions[0].ID)
					if err != nil {
						t.Fatal(err)
					}
					for _, key := range []string{"prompt", "bundleText"} {
						if _, ok := detail.Request[key]; ok {
							t.Fatalf("persistent request contains %s", key)
						}
					}
					attachments, ok := detail.Request["attachments"].([]any)
					if !ok || len(attachments) != 1 {
						t.Fatalf("expected one attachment metadata record, got %v", attachments)
					}
					if metadata, ok := attachments[0].(map[string]any); !ok || metadata["path"] != nil || metadata["kind"] != tc.mode {
						t.Fatalf("unexpected attachment metadata: %v", attachments[0])
					}
				})
			}
		})
	}
}

func TestConsultLegacyAttachmentCleanupBeforeRunnerStarts(t *testing.T) {
	t.Setenv("ORACLE_ENABLE_LEGACY_CDP", "1")
	tempDir := attachmentTempDir(t)
	root := t.TempDir()
	writeWorkspaceRootFile(t, filepath.Join(root, "plan.md"), "private file content")
	brokenHome := filepath.Join(t.TempDir(), "file-instead-of-directory")
	writeWorkspaceRootFile(t, brokenHome, "blocks session creation")
	runner := &recordingRunner{}
	server := mcpserver.New(mcpserver.Options{CWD: root, Store: session.NewStore(brokenHome), BrowserRunner: runner})
	payload := workspaceRootCall(t, server, "consult", map[string]any{
		"preset": "chatgpt-pro-heavy", "prompt": "review", "files": []string{"plan.md"}, "browserAttachments": "always",
	})
	if !payload.IsError || runner.request.Prompt != "" {
		t.Fatalf("expected session setup failure before runner starts: %+v", payload)
	}
	assertAttachmentDirEmpty(t, tempDir)
}

func attachmentTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", dir)
	return dir
}

func assertAttachmentDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary bundles left behind: %v (%v)", entries, err)
	}
}

func assertPrivateAttachment(t *testing.T, path string) {
	t.Helper()
	dir := filepath.Dir(path)
	if runtime.GOOS == "windows" {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
$ErrorActionPreference = 'Stop'
$sidType = [System.Security.Principal.SecurityIdentifier]
$sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$dirAcl = [System.IO.Directory]::GetAccessControl([System.IO.Path]::GetDirectoryName($env:ORACLE_TEST_ATTACHMENT))
$fileAcl = [System.IO.File]::GetAccessControl($env:ORACLE_TEST_ATTACHMENT)
foreach ($acl in @($dirAcl, $fileAcl)) {
    $rules = @($acl.GetAccessRules($true, $true, $sidType))
    if ($rules.Count -ne 1 -or $rules[0].IdentityReference.Value -ne $sid -or
        $rules[0].AccessControlType -ne 'Allow') { throw 'Unexpected attachment ACL' }
}
if (-not $dirAcl.AreAccessRulesProtected -or $dirAcl.GetOwner($sidType).Value -ne $sid) {
    throw 'Temporary attachment directory inherits ACLs'
}
`)
		cmd.Env = append(os.Environ(), "ORACLE_TEST_ATTACHMENT="+path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("attachment ACL check: %v\n%s", err, out)
		}
		return
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, path: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Fatalf("%s permissions = %o, want %o", path, got, want)
		}
	}
}
