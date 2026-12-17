package reload

import (
	"reflect"

	"github.com/csgurulabs/samo/internal/config"
)

func diffNonReloadable(oldCfg, newCfg *config.Config) []string {
	var warns []string
	if oldCfg == nil || newCfg == nil {
		return warns
	}
	if oldCfg.Server.Listen != newCfg.Server.Listen {
		warns = append(warns, "server.listen change requires restart, ignored")
	}
	if oldCfg.Server.ReadHeaderTimeout != newCfg.Server.ReadHeaderTimeout ||
		oldCfg.Server.ReadTimeout != newCfg.Server.ReadTimeout ||
		oldCfg.Server.WriteTimeout != newCfg.Server.WriteTimeout ||
		oldCfg.Server.IdleTimeout != newCfg.Server.IdleTimeout {
		warns = append(warns, "server timeout change requires restart, ignored")
	}
	if oldCfg.Server.MaxHeaderBytes != newCfg.Server.MaxHeaderBytes {
		warns = append(warns, "server.max_header_bytes change requires restart, ignored")
	}
	if oldCfg.Server.ShutdownTimeout != newCfg.Server.ShutdownTimeout {
		warns = append(warns, "server.shutdown_timeout change requires restart, ignored")
	}
	if oldCfg.Server.TLS.Enabled != newCfg.Server.TLS.Enabled {
		warns = append(warns, "server.tls.enabled change requires restart, ignored")
	}
	if oldCfg.Server.TLS.MinVersion != newCfg.Server.TLS.MinVersion {
		warns = append(warns, "server.tls.min_version change requires restart, ignored")
	}
	if oldCfg.Telemetry.Log.Format != newCfg.Telemetry.Log.Format {
		warns = append(warns, "telemetry.log.format change requires restart, ignored")
	}
	if !reflect.DeepEqual(oldCfg.Middlewares, newCfg.Middlewares) {
		warns = append(warns, "middlewares change requires restart, ignored")
	}
	if !reflect.DeepEqual(oldCfg.Telemetry.Metrics, newCfg.Telemetry.Metrics) {
		warns = append(warns, "telemetry.metrics change requires restart, ignored")
	}
	return warns
}
