package xo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
	sdkv1 "github.com/vatesfr/xenorchestra-go-sdk/client"
	sdkconfig "github.com/vatesfr/xenorchestra-go-sdk/pkg/config"
	sdkclient "github.com/vatesfr/xenorchestra-go-sdk/v2/client"
)

const (
	apiPrefix   = "rest/v0"
	maxErrorLen = 4 << 10
)

// Config is a Xen Orchestra connection.
type Config struct {
	Server   string
	Token    string
	Username string
	Password string
	Insecure bool
	Timeout  time.Duration
}

// Client is a read-only Xen Orchestra REST API client. HTTP transport,
// authentication, cookies, TLS and API errors are provided by the official
// Xen Orchestra Go SDK v2 client.
type Client struct {
	rest *sdkclient.Client
	cfg  Config
	user User

	statsMu     sync.Mutex
	hostStats   map[string]Stats
	hostStatsAt time.Time
}

// NewClient validates the configuration and prepares the HTTP client.
func NewClient(cfg Config) (*Client, error) {
	server := strings.TrimSpace(cfg.Server)
	if server == "" {
		return nil, errors.New(i18n.T("server URL is required"))
	}
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	base, err := url.Parse(server)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("invalid server URL"), err)
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, errors.New(i18n.Tf("unsupported scheme %q: use http or https", base.Scheme))
	}
	if base.Host == "" {
		return nil, errors.New(i18n.T("server URL has no host"))
	}
	if cfg.Token == "" && (cfg.Username == "" || cfg.Password == "") {
		return nil, errors.New(i18n.T("provide either a token or a username and password"))
	}
	if cfg.Token != "" && (cfg.Username != "" || cfg.Password != "") {
		return nil, errors.New(i18n.T("provide either a token or credentials, not both"))
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	sdkToken := cfg.Token
	if sdkToken == "" {
		// XO 5 removed the SDK v2 /auth/login endpoint. Log in through the
		// official SDK's JSON-RPC session and create a REST token, then let
		// the v2 REST client use that token like any explicit token.
		token, err := loginWithPassword(base.String(), cfg.Username, cfg.Password, cfg.Insecure)
		if err != nil {
			return nil, fmt.Errorf("failed to authenticate: %w", err)
		}
		sdkToken = token
	}
	sdkCfg, err := sdkconfig.NewWithValues(&sdkconfig.Config{
		Url:                base.String(),
		Token:              sdkToken,
		InsecureSkipVerify: cfg.Insecure,
		ClientTimeout:      timeout,
	})
	if err != nil {
		return nil, err
	}
	rest, err := sdkclient.New(sdkCfg)
	if err != nil {
		return nil, err
	}
	return &Client{rest: rest, cfg: cfg}, nil
}

func loginWithPassword(server, username, password string, insecure bool) (string, error) {
	wsURL, err := websocketURL(server)
	if err != nil {
		return "", err
	}
	sdkClient, err := sdkv1.NewClient(sdkv1.Config{
		Url:                wsURL,
		Username:           username,
		Password:           password,
		InsecureSkipVerify: insecure,
	})
	if err != nil {
		return "", err
	}
	defer sdkClient.Close()

	client, ok := sdkClient.(*sdkv1.Client)
	if !ok {
		return "", errors.New("unexpected Xen Orchestra SDK client type")
	}
	var token string
	if err := client.Call("token.create", map[string]interface{}{}, &token); err != nil {
		return "", err
	}
	if strings.TrimSpace(token) == "" {
		return "", errors.New("the Xen Orchestra SDK returned an empty authentication token")
	}
	return token, nil
}

func websocketURL(server string) (string, error) {
	u, err := url.Parse(server)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// fetch decodes one REST resource through the official SDK typed GET helper.
func fetch[T any](ctx context.Context, rest *sdkclient.Client, resource string, params map[string]any) (T, error) {
	var result T
	err := sdkclient.TypedGet(ctx, rest, resource, params, &result)
	return result, err
}

// SessionToken returns the authentication token backing the current REST
// session, including a token obtained from a username/password login.
func (c *Client) SessionToken() string {
	if c == nil || c.rest == nil {
		return ""
	}
	return c.rest.AuthToken.String()
}

// Config returns the connection configuration, without the password.
func (c *Client) Config() Config {
	cfg := c.cfg
	cfg.Password = ""
	return cfg
}

// User returns the authenticated account.
func (c *Client) User() User {
	return c.user
}

// Me validates the credentials and loads the current user.
func (c *Client) Me(ctx context.Context) (User, error) {
	user, err := fetch[User](ctx, c.rest, "users/me", nil)
	if err != nil {
		return User{}, err
	}
	c.user = user
	return user, nil
}

// Users lists the Xen Orchestra user accounts visible to the current account.
// Administrators can resolve VM creation.user UUIDs; restricted accounts may
// receive a permission error.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	return fetch[[]User](ctx, c.rest, "users", map[string]any{"fields": "*"})
}

// Inventory loads every collection in parallel. Tasks are best-effort: a user
// without task visibility can still browse the infrastructure.
func (c *Client) Inventory(ctx context.Context) (*Inventory, error) {
	inv := &Inventory{Fetched: time.Now()}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)

	run := func(load func() error) {
		wg.Go(func() {
			if err := load(); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				mu.Unlock()
			}
		})
	}

	run(func() error {
		items, err := fetch[[]VM](ctx, c.rest, "vms", fieldsQuery(vmFields))
		if err != nil {
			return err
		}
		inv.VMs = items
		return nil
	})
	run(func() error {
		items, err := fetch[[]Host](ctx, c.rest, "hosts", fieldsQuery(hostFields))
		if err != nil {
			return err
		}
		inv.Hosts = items
		return nil
	})
	run(func() error {
		items, err := fetch[[]Pool](ctx, c.rest, "pools", fieldsQuery(poolFields))
		if err != nil {
			return err
		}
		inv.Pools = items
		return nil
	})
	run(func() error {
		items, err := fetch[[]SR](ctx, c.rest, "srs", fieldsQuery(srFields))
		if err != nil {
			return err
		}
		inv.SRs = items
		return nil
	})
	run(func() error {
		items, err := fetch[[]Network](ctx, c.rest, "networks", fieldsQuery(networkFields))
		if err != nil {
			return err
		}
		inv.Networks = items
		return nil
	})
	run(func() error {
		query := fieldsQuery(taskFields)
		query["limit"] = 200
		items, err := fetch[[]Task](ctx, c.rest, "tasks", query)
		if err != nil {
			// Tasks are informational; keep the rest of the inventory usable.
			return nil
		}
		inv.Tasks = items
		return nil
	})
	run(func() error {
		items, err := fetch[[]User](ctx, c.rest, "users", map[string]any{"fields": "*"})
		if err != nil {
			// The users directory is optional (restricted accounts may not list
			// users); VM creation.user still resolves as a raw UUID.
			return nil
		}
		inv.Users = items
		return nil
	})

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inv.HostStats = c.loadHostStats(ctx, inv.Hosts)
	inv.buildIndexes()
	return inv, nil
}

// loadHostStats fetches the live CPU counters of the running hosts. The result
// is cached briefly because the inventory is reloaded after each event burst.
func (c *Client) loadHostStats(ctx context.Context, hosts []Host) map[string]Stats {
	c.statsMu.Lock()
	if c.hostStats != nil && time.Since(c.hostStatsAt) < 15*time.Second {
		cached := c.hostStats
		c.statsMu.Unlock()
		return cached
	}
	c.statsMu.Unlock()

	out := make(map[string]Stats, len(hosts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, host := range hosts {
		if !host.Enabled || !strings.EqualFold(host.PowerState, "Running") {
			continue
		}
		host := host
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			stats, err := c.HostStats(ctx, host.ID)
			if err != nil {
				return
			}
			mu.Lock()
			out[host.ID] = stats
			mu.Unlock()
		})
	}
	wg.Wait()

	c.statsMu.Lock()
	c.hostStats = out
	c.hostStatsAt = time.Now()
	c.statsMu.Unlock()
	return out
}

// Object loads a single object as a raw JSON map. It is used by the inspector
// so the Raw tab can show every field returned by XO, including fields the
// typed models do not decode.
func (c *Client) Object(ctx context.Context, collection, id string) (map[string]any, error) {
	return fetch[map[string]any](ctx, c.rest, path.Join(collection, id), nil)
}

// ObjectRaw is Object plus the original JSON document, indented while keeping
// the server's field order. The Raw tab uses it so the document reads like the
// XO response instead of an alphabetically sorted map.
func (c *Client) ObjectRaw(ctx context.Context, collection, id string) (map[string]any, []byte, error) {
	resource := path.Join(collection, id)
	resp, err := sdkclient.RawGet(ctx, c.rest, resource)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, nil, err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err == nil {
		raw = pretty.Bytes()
	}
	return object, raw, nil
}

// Decode converts a raw object into one of the typed models.
func Decode[T any](object map[string]any) (T, error) {
	var value T
	data, err := json.Marshal(object)
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(data, &value)
	return value, err
}

// VM loads a single virtual machine with every field.
func (c *Client) VM(ctx context.Context, id string) (VM, error) {
	return fetch[VM](ctx, c.rest, path.Join("vms", id), nil)
}

// Host loads a single host with every field.
func (c *Client) Host(ctx context.Context, id string) (Host, error) {
	return fetch[Host](ctx, c.rest, path.Join("hosts", id), nil)
}

// Pool loads a single pool with every field.
func (c *Client) Pool(ctx context.Context, id string) (Pool, error) {
	return fetch[Pool](ctx, c.rest, path.Join("pools", id), nil)
}

// SR loads a single storage repository with every field.
func (c *Client) SR(ctx context.Context, id string) (SR, error) {
	return fetch[SR](ctx, c.rest, path.Join("srs", id), nil)
}

// Network loads a single network with every field.
func (c *Client) Network(ctx context.Context, id string) (Network, error) {
	return fetch[Network](ctx, c.rest, path.Join("networks", id), nil)
}

// Task loads a single task with every field.
func (c *Client) Task(ctx context.Context, id string) (Task, error) {
	return fetch[Task](ctx, c.rest, path.Join("tasks", id), nil)
}

// VMTemplates lists the VM templates that can be used as a base for a new VM.
// It is read-only and is used by the creation preview.
func (c *Client) VMTemplates(ctx context.Context) ([]VM, error) {
	query := fieldsQuery("id,name_label,name_description,CPUs,memory,os_version,$pool," +
		"template_info,$VBDs,VIFs,boot,bios_strings,secureBoot,isDefaultTemplate,needsVtpm," +
		"tags,virtualizationMode,high_availability,coresPerSocket")
	return fetch[[]VM](ctx, c.rest, "vm-templates", query)
}

// VMDisks lists the virtual disks attached to a VM.
func (c *Client) VMDisks(ctx context.Context, id string) ([]VDI, error) {
	return fetch[[]VDI](ctx, c.rest, path.Join("vms", id, "vdis"), fieldsQuery(vdiFields))
}

// VBD loads a virtual block device.
func (c *Client) VBD(ctx context.Context, id string) (VBD, error) {
	return fetch[VBD](ctx, c.rest, path.Join("vbds", id), nil)
}

// VDI loads a virtual disk image.
func (c *Client) VDI(ctx context.Context, id string) (VDI, error) {
	return fetch[VDI](ctx, c.rest, path.Join("vdis", id), nil)
}

// VDIs lists the virtual disk images visible to the account.
func (c *Client) VDIs(ctx context.Context) ([]VDI, error) {
	return fetch[[]VDI](ctx, c.rest, "vdis", fieldsQuery(vdiFields))
}

// VIF loads a virtual network interface.
func (c *Client) VIF(ctx context.Context, id string) (VIF, error) {
	return fetch[VIF](ctx, c.rest, path.Join("vifs", id), nil)
}

// VMStats loads the live XAPI statistics of a VM.
func (c *Client) VMStats(ctx context.Context, id string) (Stats, error) {
	return c.stats(ctx, path.Join("vms", id, "stats"))
}

// HostStats loads the live XAPI statistics of a host.
func (c *Client) HostStats(ctx context.Context, id string) (Stats, error) {
	return c.stats(ctx, path.Join("hosts", id, "stats"))
}

type statsResponse struct {
	EndTimestamp float64 `json:"endTimestamp"`
	Interval     float64 `json:"interval"`
	Stats        struct {
		CPUUsage   []*float64            `json:"cpuUsage"`
		CPUs       map[string][]*float64 `json:"cpus"`
		Memory     []*float64            `json:"memory"`
		MemoryFree []*float64            `json:"memoryFree"`
	} `json:"stats"`
}

// stats decodes an XAPI stats response and extracts the latest values and the
// time series used by the charts.
func (c *Client) stats(ctx context.Context, resource string) (Stats, error) {
	response, err := fetch[statsResponse](ctx, c.rest, resource, nil)
	if err != nil {
		return Stats{}, err
	}

	end := time.Now()
	if response.EndTimestamp > 0 {
		end = time.Unix(int64(response.EndTimestamp), 0)
	}
	interval := time.Duration(response.Interval) * time.Second
	if interval <= 0 {
		interval = time.Minute
	}

	stats := Stats{Interval: interval}
	if len(response.Stats.CPUUsage) > 0 {
		stats.CPU = seriesFromValues(response.Stats.CPUUsage, end, interval)
	} else if len(response.Stats.CPUs) > 0 {
		stats.CPU = seriesFromCores(response.Stats.CPUs, end, interval)
	}
	stats.Memory = seriesFromMemory(response.Stats.Memory, response.Stats.MemoryFree, end, interval)

	if len(stats.CPU) > 0 {
		stats.CPUPercent = stats.CPU[len(stats.CPU)-1].V
		stats.Available = true
	}
	if len(stats.Memory) > 0 {
		stats.MemUsed = stats.Memory[len(stats.Memory)-1].V
	}
	if total, ok := lastValue(response.Stats.Memory); ok {
		stats.MemTotal = total
		stats.Available = true
	}
	return stats, nil
}

func lastValue(values []*float64) (float64, bool) {
	for _, value := range slices.Backward(values) {
		if value != nil {
			return *value, true
		}
	}
	return 0, false
}

func seriesFromValues(values []*float64, end time.Time, interval time.Duration) []Sample {
	start := end.Add(-time.Duration(len(values)-1) * interval)
	out := make([]Sample, 0, len(values))
	for index, value := range values {
		if value == nil {
			continue
		}
		out = append(out, Sample{T: start.Add(time.Duration(index) * interval), V: *value})
	}
	return out
}

func seriesFromCores(cores map[string][]*float64, end time.Time, interval time.Duration) []Sample {
	length := 0
	for _, values := range cores {
		length = max(length, len(values))
	}
	if length == 0 {
		return nil
	}
	start := end.Add(-time.Duration(length-1) * interval)
	out := make([]Sample, 0, length)
	for index := range length {
		var sum float64
		var count int
		for _, values := range cores {
			if index >= len(values) || values[index] == nil {
				continue
			}
			sum += *values[index]
			count++
		}
		if count == 0 {
			continue
		}
		out = append(out, Sample{T: start.Add(time.Duration(index) * interval), V: sum / float64(count)})
	}
	return out
}

func seriesFromMemory(total, free []*float64, end time.Time, interval time.Duration) []Sample {
	length := min(len(total), len(free))
	if length == 0 {
		return nil
	}
	start := end.Add(-time.Duration(length-1) * interval)
	out := make([]Sample, 0, length)
	for index := range length {
		if total[index] == nil || free[index] == nil {
			continue
		}
		if *free[index] < 0 || *free[index] > *total[index] {
			continue
		}
		out = append(out, Sample{T: start.Add(time.Duration(index) * interval), V: *total[index] - *free[index]})
	}
	return out
}

// newStreamRequest prepares the long-lived SSE request with the SDK client's
// base URL and authentication token. The SDK does not expose the event stream
// yet, so the request reuses its transport without the regular timeout.
func (c *Client) newStreamRequest(ctx context.Context, resource string) (*http.Request, *http.Client, error) {
	target := *c.rest.BaseURL
	target.Path = path.Join(target.Path, resource)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.AddCookie(&http.Cookie{Name: "authenticationToken", Value: c.rest.AuthToken.String()})
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	return req, &http.Client{Transport: c.rest.HttpClient.Transport}, nil
}

func fieldsQuery(fields string) map[string]any {
	query := map[string]any{}
	if fields != "" {
		query["fields"] = fields
	}
	return query
}

// Inventory field lists. Requesting fields explicitly is required: without it
// the collections only return href URLs.
const (
	vmFields = "id,name_label,name_description,power_state,CPUs,memory,os_version," +
		"mainIpAddress,addresses,tags,auto_poweron,high_availability,startTime," +
		"installTime,virtualizationMode,secureBoot,coresPerSocket,vga,videoram," +
		"$pool,$container,VIFs,$VBDs,creation,snapshots,current_operations," +
		"blockedOperations,other"
	hostFields = "id,name_label,name_description,power_state,enabled,memory,cpus," +
		"version,build,hostname,address,productBrand,$pool,residentVms," +
		"current_operations,tags"
	poolFields = "id,name_label,name_description,master,default_SR,HA_enabled,cpus," +
		"platform_version,auto_poweron,$pool,tags"
	srFields = "id,name_label,name_description,size,physical_usage,usage,SR_type," +
		"content_type,shared,inMaintenanceMode,$pool,$container,tags," +
		"current_operations,allocationStrategy"
	networkFields = "id,name_label,name_description,MTU,bridge,PIFs,VIFs,$pool," +
		"automatic,isBonded,defaultIsLocked,tags,current_operations"
	taskFields = "id,name,status,start,end,progress,properties,infos,warnings,method"
	vdiFields  = "id,name_label,name_description,VDI_type,virtual_size,size,usage," +
		"read_only,sharable,missing,$SR,$pool,current_operations"
)

// Index builds the lookup tables used by name resolution helpers. It is
// called by Inventory; tests that construct an Inventory by hand must call it.
func (inv *Inventory) Index() {
	inv.buildIndexes()
}

func (inv *Inventory) buildIndexes() {
	inv.poolsByID = make(map[string]*Pool, len(inv.Pools))
	for i := range inv.Pools {
		inv.poolsByID[inv.Pools[i].ID] = &inv.Pools[i]
	}
	inv.hostsByID = make(map[string]*Host, len(inv.Hosts))
	for i := range inv.Hosts {
		inv.hostsByID[inv.Hosts[i].ID] = &inv.Hosts[i]
	}
	inv.srsByID = make(map[string]*SR, len(inv.SRs))
	for i := range inv.SRs {
		inv.srsByID[inv.SRs[i].ID] = &inv.SRs[i]
	}
	inv.networksByID = make(map[string]*Network, len(inv.Networks))
	for i := range inv.Networks {
		inv.networksByID[inv.Networks[i].ID] = &inv.Networks[i]
	}
	inv.vmsByID = make(map[string]*VM, len(inv.VMs))
	for i := range inv.VMs {
		inv.vmsByID[inv.VMs[i].ID] = &inv.VMs[i]
	}
	inv.usersByID = make(map[string]*User, len(inv.Users))
	for i := range inv.Users {
		inv.usersByID[inv.Users[i].ID] = &inv.Users[i]
	}
	slices.SortFunc(inv.Tasks, func(a, b Task) int {
		return cmp.Compare(b.Start, a.Start)
	})
}

// PoolName resolves a pool identifier.
func (inv *Inventory) PoolName(id string) string {
	if pool, ok := inv.poolsByID[id]; ok {
		return pool.Name
	}
	return ""
}

// HostName resolves a host identifier.
func (inv *Inventory) HostName(id string) string {
	if host, ok := inv.hostsByID[id]; ok {
		return host.Name
	}
	return ""
}

// SRName resolves a storage repository identifier.
func (inv *Inventory) SRName(id string) string {
	if sr, ok := inv.srsByID[id]; ok {
		return sr.Name
	}
	return ""
}

// NetworkName resolves a network identifier.
func (inv *Inventory) NetworkName(id string) string {
	if network, ok := inv.networksByID[id]; ok {
		return network.Name
	}
	return ""
}

// VMName resolves a VM identifier.
func (inv *Inventory) VMName(id string) string {
	if vm, ok := inv.vmsByID[id]; ok {
		return vm.Name
	}
	return ""
}

// Pool returns a pool by identifier.
func (inv *Inventory) Pool(id string) (Pool, bool) {
	pool, ok := inv.poolsByID[id]
	if !ok {
		return Pool{}, false
	}
	return *pool, true
}

// VM returns a VM by identifier.
func (inv *Inventory) VM(id string) (VM, bool) {
	vm, ok := inv.vmsByID[id]
	if !ok {
		return VM{}, false
	}
	return *vm, true
}

// Host returns a host by identifier.
func (inv *Inventory) Host(id string) (Host, bool) {
	host, ok := inv.hostsByID[id]
	if !ok {
		return Host{}, false
	}
	return *host, true
}

// User returns a Xen Orchestra user account by identifier when the users
// directory was readable during the snapshot.
func (inv *Inventory) User(id string) (User, bool) {
	user, ok := inv.usersByID[id]
	if !ok {
		return User{}, false
	}
	return *user, true
}

// UserName resolves a user identifier to its display name.
func (inv *Inventory) UserName(id string) string {
	if user, ok := inv.usersByID[id]; ok {
		return user.DisplayName()
	}
	return ""
}

// SR returns a storage repository by identifier.
func (inv *Inventory) SR(id string) (SR, bool) {
	sr, ok := inv.srsByID[id]
	if !ok {
		return SR{}, false
	}
	return *sr, true
}
