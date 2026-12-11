// Package flipper is a small Flipper Zero RPC client over USB serial and
// Bluetooth LE, plus the OpenPrintTag remote protocol spoken by the
// openprinttag.fap app in "PC mode" (started with the argument "RPC").
//
// Layers:
//
//   - Transport: a byte pipe to the Flipper RPC session. OpenSerial opens the
//     USB CDC port (VID 0x0483, PID 0x5740) at 230400 baud and switches the CLI
//     into RPC mode with "start_rpc_session". OpenBLE connects to the Flipper
//     BLE serial service; the RPC session opens automatically on connect.
//   - RPC: varint-length-delimited PB_Main protobuf messages, encoded by hand
//     (no generated code). Requests are matched to responses by command_id;
//     unsolicited AppDataExchange and AppStateResponse messages are queued.
//   - Device: the openprinttag.fap byte protocol on top of DataExchange
//     (READ, WRITE, CANCEL, PING; STATUS texts and ERROR messages).
//
// # Bluetooth on Linux (BlueZ, e.g. Raspberry Pi)
//
// The Flipper only lets an authenticated (paired and bonded) link use the
// serial characteristics. The Flipper pairs with passkey entry (it shows a PIN
// the host has to type), so this package never triggers pairing itself: a
// programmatic pair without a passkey makes the Flipper drop the link. The
// Flipper has to be bonded once by the OS. On Linux, from a shell:
//
//	bluetoothctl
//	  scan on                      # wait until the Flipper shows up
//	  pair  AA:BB:CC:DD:EE:FF      # type the PIN shown on the Flipper
//	  trust AA:BB:CC:DD:EE:FF
//	  disconnect AA:BB:CC:DD:EE:FF
//	  quit
//
// On the Flipper, Bluetooth must be on (Settings > Bluetooth). OpenBLE checks
// the BlueZ "Paired" property before connecting and maps authentication and
// permission errors to ErrBLENotPaired with the instructions above. The
// process needs access to the system D-Bus (the "bluetooth" group or root).
//
// On Windows pair it once in Settings > Bluetooth & devices > Add device (type
// the PIN shown on the Flipper). Failures to read or subscribe to the serial
// characteristics after connecting are reported as ErrBLENotPaired.
//
// The BLE adapter is enabled once and reused. Scans and connection attempts
// are serialized: ScanBLE and OpenBLE never run at the same time.
package flipper
