package python

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"myaaw/internal/agent/tools"
	"myaaw/internal/agentdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const toolSchema = `{
    "type": "function",
    "function": {
        "name": "python",
        "description": "Executes Python code and returns the result. This tool supports installing additional packages and stdin input. It uses a virtual environment (auto-created if missing). Output is truncated at 32KB; full results are saved to logs.",
        "parameters": {
            "type": "object",
            "properties": {
                "code": {
                    "type": "string",
                    "description": "Python code to execute"
                },
                "timeout": {
                    "type": "integer",
                    "description": "Timeout in seconds (optional)"
                },
                "input": {
                    "type": "string",
                    "description": "Input for stdin (optional)"
                },
                "packages": {
                    "type": "string",
                    "description": "List of Python packages to install, comma-separated (optional)"
                },
                "async": {
                    "type": "boolean",
                    "description": "If true, runs the command in the background. MUST be true if timeout > 60."
                }
            },
            "required": [
                "code",
                "async"
            ]
        }
    }
}`

func init() {
	tools.RegisterBuiltin("python", NewPythonTool())
}

type PythonTool struct{}

type PythonArgs struct {
	Code     string `json:"code"`
	Timeout  int    `json:"timeout,omitempty"`
	Input    string `json:"input,omitempty"`
	Packages string `json:"packages,omitempty"`
	Async    bool   `json:"async,omitempty"`
}

func NewPythonTool() *PythonTool {
	return &PythonTool{}
}

func (p *PythonTool) ToolDefinition() []byte {
	return []byte(toolSchema)
}

func (p *PythonTool) CallTool(arguments string, tctx *tools.ToolsContext) string {
	return p.CallToolContext(context.Background(), arguments, tctx)
}

func (p *PythonTool) ExecutionMode() tools.ExecutionMode {
	return tools.ExecutionSequential
}

func (p *PythonTool) CallToolContext(ctx context.Context, arguments string, tctx *tools.ToolsContext) string {
	var args PythonArgs
	err := json.Unmarshal([]byte(arguments), &args)
	if err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	if args.Timeout > 60 && !args.Async {
		return "Error: Timeout is set to > 60 seconds, but async is false. You MUST set async to true for tasks that take longer than 60 seconds to prevent blocking the system."
	}

	if args.Async {
		jobID := fmt.Sprintf("job_%d", time.Now().UnixNano())
		resultsDir, err := agentdir.ActiveJobsDir()
		if err != nil {
			return fmt.Sprintf("Error resolving agent jobs dir: %v", err)
		}
		if err := os.MkdirAll(resultsDir, 0755); err != nil {
			return fmt.Sprintf("Error creating jobs dir: %v", err)
		}

		outputPath := filepath.Join(resultsDir, jobID+".log")

		go func() {
			// Background jobs intentionally outlive the request.
			outStr := p.executePython(context.Background(), args, tctx)
			err := os.WriteFile(outputPath, []byte(outStr), 0644)
			if err != nil {
				log.Printf("Error writing async output to file %s: %v", outputPath, err)
			}
		}()

		baseInstruction := fmt.Sprintf("Python script started in background. The output will be saved to: %s. IMPORTANT: You MUST immediately use the 'cron' tool to schedule a reminder for yourself to read this file and notify the user of the result.", outputPath)
		if args.Timeout > 300 {
			return baseInstruction + " Since the timeout is > 5 minutes, you MUST schedule multiple cron jobs at intervals to check the progress in case it finishes much earlier."
		}
		return baseInstruction + " Estimate a reasonable wait time based on the task."
	}

	return p.executePython(ctx, args, tctx)
}

func (p *PythonTool) executePython(parent context.Context, args PythonArgs, tctx *tools.ToolsContext) string {
	// Create temporary directory for Python code
	tempDir, err := os.MkdirTemp("", "python-exec-*")
	if err != nil {
		return fmt.Sprintf("Error creating temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	scriptPath := filepath.Join(tempDir, "script.py")
	err = os.WriteFile(scriptPath, []byte(args.Code), 0644)
	if err != nil {
		return fmt.Sprintf("Error writing script file: %v", err)
	}

	// 1. Check/Setup Virtual Environment
	myaawDir, err := agentdir.ActiveHome()
	if err != nil {
		return fmt.Sprintf("Error resolving agent home: %v", err)
	}
	if err := os.MkdirAll(myaawDir, 0755); err != nil {
		return fmt.Sprintf("Error creating myaaw home dir: %v", err)
	}

	venvDir := filepath.Join(myaawDir, ".venv")
	pythonBin := filepath.Join(venvDir, "bin", "python")
	pipBin := filepath.Join(venvDir, "bin", "pip")

	// When a conversation is attached to a project that already has its own
	// .venv, prefer that project's interpreter so imports match the project.
	workingDir := ""
	if tctx != nil && strings.TrimSpace(tctx.WorkingDir) != "" {
		wd := strings.TrimSpace(tctx.WorkingDir)
		if info, err := os.Stat(wd); err == nil && info.IsDir() {
			workingDir = wd
			projectVenvPython := filepath.Join(wd, ".venv", "bin", "python")
			projectVenvPip := filepath.Join(wd, ".venv", "bin", "pip")
			if info, err := os.Stat(projectVenvPython); err == nil && !info.IsDir() {
				venvDir = filepath.Join(wd, ".venv")
				pythonBin = projectVenvPython
				pipBin = projectVenvPip
			}
		}
	}

	// Create venv if it doesn't exist
	if _, err := os.Stat(pythonBin); os.IsNotExist(err) {
		log.Println("Creating Python virtual environment...")
		cmd := exec.CommandContext(parent, tools.ResolveCommand("python3"), "-m", "venv", venvDir)
		cmd.Env = tools.UserEnv()
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Sprintf("Error creating virtual environment: %v\nOutput: %s", err, string(output))
		}
	}

	// 2. Install Packages if requested
	if args.Packages != "" {
		packages := strings.Split(args.Packages, ",")
		for i := range packages {
			packages[i] = strings.TrimSpace(packages[i])
		}

		if len(packages) > 0 {
			log.Printf("Installing Python packages: %v", packages)
			// Using pip install from venv
			pipArgs := append([]string{"install"}, packages...)
			cmd := exec.CommandContext(parent, pipBin, pipArgs...)
			cmd.Env = tools.UserEnv()
			if output, err := cmd.CombinedOutput(); err != nil {
				return fmt.Sprintf("Error installing packages: %v\nOutput: %s", err, string(output))
			}
		}
	}

	// 3. Execute Script
	timeout := 60 * time.Second // Default timeout
	if args.Timeout > 0 {
		timeout = time.Duration(args.Timeout) * time.Second
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, pythonBin, scriptPath)

	// Expose the active agent root to skills that persist their own data.
	// UserEnv carries the login-shell PATH so scripts can find user toolchains.
	cmd.Env = tools.UserEnv()
	if agentRoot, err := agentdir.ActiveRoot(); err == nil {
		cmd.Env = tools.SetEnv(cmd.Env, "MYAAW_AGENT", agentdir.Active())
		cmd.Env = tools.SetEnv(cmd.Env, "MYAAW_AGENT_ROOT", agentRoot)
	}

	// Set Working Directory to the attached project directory or myaaw home.
	if workingDir != "" {
		cmd.Dir = workingDir
		cmd.Env = tools.SetEnv(cmd.Env, "MYAAW_WORKING_DIR", workingDir)
	} else {
		cmd.Dir = myaawDir
	}

	// Handle Stdin
	if args.Input != "" {
		cmd.Stdin = strings.NewReader(args.Input)
	}

	output, err := cmd.CombinedOutput()

	// 4. Handle Output & Truncation
	const maxOutputSize = 32 * 1024
	outStr := string(output)

	if len(outStr) > maxOutputSize {
		// Save full output to a file
		logPath := "unknown"
		logsDir := filepath.Join(myaawDir, ".logs")
		os.MkdirAll(logsDir, 0755)
		if f, err := os.CreateTemp(logsDir, "python-output-*.log"); err == nil {
			f.Write(output)
			logPath = f.Name()
			f.Close()
		}

		outStr = outStr[:maxOutputSize] + fmt.Sprintf("\n\n... [Output truncated because it exceeded 32KB limit. Full output saved to: %s. Use 'read_file' tool with start_line and end_line to read it.] ...", logPath)
	}

	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Sprintf("Error: Script execution timed out after %v.\nPartial Output:\n%s", timeout, outStr)
	}
	if parent.Err() != nil {
		return fmt.Sprintf("Error: Script execution canceled: %v\nPartial Output:\n%s", parent.Err(), outStr)
	}

	if err != nil {
		return fmt.Sprintf("Error executing script: %v\nOutput:\n%s", err, outStr)
	}

	return outStr
}
