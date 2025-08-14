package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

type ModemClient struct {
	port    serial.Port
	scanner *bufio.Scanner
}

type LPACRequest struct {
	Type    string  `json:"type"`
	Payload Request `json:"payload"`
}

type Request struct {
	Func  string `json:"func"`
	Param any    `json:"param"`
}

type LPACResponse struct {
	Type    string   `json:"type"`
	Payload Response `json:"payload"`
}

type Response struct {
	ECode *int   `json:"ecode,omitempty"`
	Data  any    `json:"data,omitempty"`
	Env   string `json:"env,omitempty"`
}

const modemDevice = "/dev/ttyUSB3"

var (
	modemTimeout = 60 * time.Second

	sessionId = -1

	cchoRegex    = regexp.MustCompile(`(?m)^(\d+)$`)
	cglaRegex    = regexp.MustCompile(`\+CGLA:\s*(\d+),"([^"]+)"`)
	dualsimRegex = regexp.MustCompile(`\++GTDUALSIM :\s*(\d+).*"`)
)

func NewModemClient(portName string) (*ModemClient, error) {
	mode := &serial.Mode{
		BaudRate: 115200,
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		return nil, fmt.Errorf("failed to open port %s: %w", portName, err)
	}

	return &ModemClient{
		port:    port,
		scanner: bufio.NewScanner(port),
	}, nil
}

func (m *ModemClient) Close() error {
	return m.port.Close()
}

func (m *ModemClient) SendCommand(command string) (string, error) {
	// Send command
	_, err := m.port.Write([]byte(command + "\r\n"))
	if err != nil {
		return "", fmt.Errorf("failed to send command: %w", err)
	}

	// Read response
	var response strings.Builder
	deadline := time.Now().Add(modemTimeout)

	for time.Now().Before(deadline) {
		m.port.SetReadTimeout(100 * time.Millisecond)

		if m.scanner.Scan() {
			line := strings.TrimSpace(m.scanner.Text())
			if line == "" {
				continue
			}

			response.WriteString(line + "\n")

			// Check for command completion
			if line == "OK" || line == "ERROR" || strings.HasPrefix(line, "+CME ERROR") {
				return response.String(), nil
			}
		}
	}

	return "", fmt.Errorf("timeout waiting for response to: %s", command)
}

func main() {
	if len(os.Args) == 1 {
		fmt.Println(`Usage: lpac-fm350-gl-wrapper <original lpac command>
  i.e: $ ./lpac-fm350-gl-wrapper profile list`)
		os.Exit(1)
	}

	lpacBin, err := exec.LookPath("lpac")
	if err != nil {
		panic("Please download and install lpac (https://github.com/estkme-group/lpac)")
	}
	lpacCmd := exec.Command(lpacBin, os.Args[1:]...)
	lpacCmd.Env = append(lpacCmd.Env, "LPAC_APDU=stdio")

	stdout, _ := lpacCmd.StdoutPipe()
	stdin, _ := lpacCmd.StdinPipe()

	stdinReader := bufio.NewReader(stdout)
	stdoutWriter := bufio.NewWriter(stdin)
	if err = lpacCmd.Start(); err != nil {
		panic("Failed to launch lpac, " + err.Error())
	}

	client, err := NewModemClient(modemDevice)
	if err != nil {
		fmt.Println("Failed to create modem client: ", err)
		os.Exit(1)
	}
	defer client.Close()

	// // Switch to ESIM mode
	resp, err := client.SendCommand("AT+GTDUALSIM?")
	if err != nil {
		panic(err)
	}
	dualsimResp := dualsimRegex.FindAllStringSubmatch(resp, -1)
	if dualsimResp[0][1] != "1" {
		atResp, err := client.SendCommand("AT+GTDUALSIM=1")
		if err != nil {
			panic(err)
		}
		if strings.LastIndex(atResp, "ERROR") > -1 {
			fmt.Println("error: failed to switch to ESIM", atResp)
			os.Exit(1)
		}
	}

	// Parse lpac command output
	go func() {
		for {
			input, _ := stdinReader.ReadString('\n')
			if input == "" {
				continue
			}

			var req LPACRequest
			if err = json.Unmarshal([]byte(input), &req); err != nil {
				fmt.Print(input)
				continue
			}

			if req.Type != "apdu" {
				fmt.Print(input)
				continue
			}

			resp := LPACResponse{Type: "apdu", Payload: Response{ECode: new(int)}}
			switch req.Payload.Func {
			case "connect":
				// Make sure channels are closed
				client.SendCommand("AT+CCHC=1")
				client.SendCommand("AT+CCHC=2")
				client.SendCommand("AT+CCHC=3")
				client.SendCommand("AT+CCHC=4")
				*resp.Payload.ECode = 0

			case "disconnect":
				*resp.Payload.ECode = 0

			case "logic_channel_open":
				atResp, err := client.SendCommand("AT+CCHO=\"" + req.Payload.Param.(string) + "\"")
				if err != nil {
					panic(err)
				}
				if strings.LastIndex(atResp, "ERROR") > -1 {
					fmt.Println("error: failed to open logical channel:", atResp)
					os.Exit(1)
				}
				cchoResp := cchoRegex.FindAllStringSubmatch(atResp, -1)
				sessionId, _ = strconv.Atoi(cchoResp[0][1])
				*resp.Payload.ECode = sessionId

			case "logic_channel_close":
				client.SendCommand("AT+CCHC=" + req.Payload.Param.(string))
				*resp.Payload.ECode = 0

			case "transmit":
				apdu := strings.ToUpper(req.Payload.Param.(string))
				atResp, err := client.SendCommand(fmt.Sprintf("AT+CGLA=%d,%d,\"%s\"", sessionId, len(apdu), apdu))
				if err != nil {
					panic(err)
				}
				cglaResp := cglaRegex.FindAllStringSubmatch(atResp, -1)
				*resp.Payload.ECode = sessionId
				resp.Payload.Data = cglaResp[0][2]
			}

			respJson, _ := json.Marshal(resp)
			_, _ = stdoutWriter.WriteString(string(respJson) + "\r\n")
			_ = stdoutWriter.Flush()
		}
	}()

	_ = lpacCmd.Wait()
}
