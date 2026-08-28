/*
** Copyright (C) 2001-2026 Zabbix SIA
**
** This program is free software: you can redistribute it and/or modify it under the terms of
** the GNU Affero General Public License as published by the Free Software Foundation, version 3.
**
** This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY;
** without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
** See the GNU Affero General Public License for more details.
**
** You should have received a copy of the GNU Affero General Public License along with this program.
** If not, see <https://www.gnu.org/licenses/>.
**/

package plugin

import (
	"context"
	"errors"
	"strconv"
	"time"

	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/metric"
	"golang.zabbix.com/sdk/plugin"
	"golang.zabbix.com/sdk/uri"
	"golang.zabbix.com/sdk/zbxerr"
)

// Name is the plugin name.
const Name = "MongoDB"

var Impl Plugin

// Plugin -
type Plugin struct {
	plugin.Base
	connMgr *ConnManager
	options PluginOptions
}

// Export metrics.
//
//nolint:gocyclo,cyclop
func (p *Plugin) Export(key string, rawParams []string, ctx plugin.ContextProvider) (any, error) {
	m, ok := metrics[key]
	if !ok {
		return nil, errs.Wrapf(zbxerr.ErrorUnsupportedMetric, "unknown metric %q", key)
	}

	params, _, hc, err := m.EvalParams(rawParams, p.options.Sessions)
	if err != nil {
		return nil, err
	}

	err = metric.SetDefaults(params, hc, p.options.Default)
	if err != nil {
		return nil, err
	}

	uri, err := uri.NewWithCreds(params["URI"], params["User"], params["Password"], handlers.UriDefaults)
	if err != nil {
		return nil, err
	}

	handleMetric := getHandlerFunc(key)
	if handleMetric == nil {
		return nil, zbxerr.ErrorUnsupportedMetric
	}

	connectionTimeout, err := p.getConnectionTimeout(params)
	if err != nil {
		return nil, err
	}

	if ctx.LegacyTimeout() {
		p.Debugf("using legacy timeout")

		ctx = plugin.OverrideTimeout(ctx, time.Now(), p.options.LegacyTimeout)
	}

	p.Tracef("query timeout set to: %d", ctx.Timeout())
	p.Tracef("connection timeout set to: %d", connectionTimeout)

	conn, err := p.connMgr.GetConnection(uri, params, connectionTimeout)
	if err != nil {
		// Special logic of processing connection errors should be used if mongodb.ping is requested
		// because it must return pingFailed if any error occurred.
		if key == keyPing {
			p.Debugf("%s", err)

			return handlers.PingFailed, nil
		}

		p.Errf("%s", err)

		return nil, err
	}

	p.Debugf("Params: %v", metric.SanitizeParams(params, []string{uriParam, passwordParam}))

	result, err := handleMetric(ctx, conn, params)
	if err != nil {
		p.Errf("%s", err)

		ctxErr := ctx.Err()

		if ctxErr != nil && errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, errs.New("request execution timeout exceeded")
		}

		return nil, errs.Wrap(err, "failed to run command")
	}

	return result, err
}

// Start implements the Runner interface and performs initialization when plugin is activated.
func (p *Plugin) Start() {
	handlers.Logger = p.Logger
	p.connMgr = NewConnManager(
		time.Duration(p.options.KeepAlive)*time.Second,
		p.Logger,
	)
}

// Stop implements the Runner interface and frees resources when plugin is deactivated.
func (p *Plugin) Stop() {
	p.connMgr.Destroy()
	p.connMgr = nil
}

func (p *Plugin) getConnectionTimeout(params map[string]string) (int, error) {
	var (
		connectionTimeout int
		err               error
	)

	connectionTimeout, err = strconv.Atoi(params["ConnectionTimeout"])
	if err != nil {
		// shouldn't happen anyway
		p.Tracef("failed to convert parameter connection timeout %s", err.Error())

		connectionTimeout, err = strconv.Atoi(p.options.Default.ConnectionTimeout)
		if err != nil {
			p.Tracef("failed to convert default connection timeout %s", err.Error())

			return 0, errs.New("failed to get connection timeout")
		}
	}

	return connectionTimeout, nil
}
