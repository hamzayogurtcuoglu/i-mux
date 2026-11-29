package limits

// IANA zones named in limit messages ("(Europe/Istanbul)"): Windows has no
// zoneinfo of its own, so the binary carries Go's. macOS and Linux read the
// system's (/usr/share/zoneinfo); where a zone is missing, ParseReset uses
// local time.
import _ "time/tzdata"
