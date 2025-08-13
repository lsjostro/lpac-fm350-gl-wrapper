# LPAC wrapper for Fibocom FM350-GL

## How to Build

```bash
$ go build
# Cross compile to RPI 32-bit
$ GOOS=linux GOARCH=arm GOARM=7 go build
# Cross compile to RPI 64-bit
$ GOOS=linux GOARCH=arm64 go build
```

## How to run

Make sure you have `lpac` tool installed and accessable from your environment PATH.

example:

```bash
$ ./lpac-fm350-gl-wrapper profile list | jq
{
  "type": "lpa",
  "payload": {
    "code": 0,
    "message": "success",
    "data": [
      {
        "iccid": "8944476500004671090",
        "isdpAid": "a0000005591010ffffffff8900001100",
        "profileState": "disabled",
        "profileNickname": null,
        "serviceProviderName": "Speedtest Travel",
        "profileName": "BetterRoaming",
        "iconType": null,
        "icon": null,
        "profileClass": "operational"
      }
    ]
  }
}

# Download a eSIM profile
$ ./lpac-fm350-gl-wrapper profile download -a 'LPA:1$rsp.truphone.com$QRF-SPEEDTEST'

```
