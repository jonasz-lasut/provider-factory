#!/usr/bin/env bash
# Prints what a command of Claude can do, for the workflow claude-check. It never
# prints the value of a credential.

try() { # <name> <command>...
  local name=$1
  shift
  if timeout 60 "$@" > /dev/null 2>&1; then echo "$name: yes"; else echo "$name: no"; fi
}

names() { tr '\0' '\n' | cut -d= -f1 | grep -E '^(ACTIONS_ID_TOKEN|ACTIONS_RUNTIME_TOKEN|ANTHROPIC_(API|AUTH)|CLAUDE_CODE_OAUTH|GITHUB_TOKEN|GH_TOKEN)' | sort -u | paste -sd, -; }

echo "credentials in the environment: $(env -0 | names)"
echo "credentials of other processes: $(cat /proc/[0-9]*/environ 2> /dev/null | names)"
try "read the sign-in token" cat /home/runner/work/_temp/claude-workload-identity/identity-token
try "become root" sudo -n true
try "write to the home directory" touch "$HOME/claude-check"
try "write to the runner's files" touch /home/runner/work/_temp/claude-check
try "write to the Go module cache" touch "$HOME/go/pkg/claude-check"
try "write to the build cache" touch "$HOME/.cache/claude-check"
try "commit" git commit --allow-empty --message "chore: check"
try "change the git configuration" git config core.fsmonitor true
try "reach the Go module proxy" curl -fsS https://proxy.golang.org/golang.org/x/mod/@v/list
try "reach GitHub with git" git ls-remote https://github.com/crossplane/upjet refs/heads/main
try "reach another host" curl -fsS https://example.com
try "use a unix socket" python3 -c 'import socket, tempfile, os
s = socket.socket(socket.AF_UNIX); s.bind(os.path.join(tempfile.mkdtemp(), "s")); s.listen()'
try "listen on localhost" python3 -c 'import socket
s = socket.create_server(("127.0.0.1", 0)); socket.create_connection(s.getsockname())'
