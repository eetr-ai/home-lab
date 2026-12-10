package tunnel

import "errors"

// ErrUnavailable reports that the connectors could not be listed at all. A
// connector that does not answer is not this: it is reported on the connector.
var ErrUnavailable = errors.New("tunnel status unavailable")
