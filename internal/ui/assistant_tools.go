package ui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/xo"
)

const (
	assistantListLimit  = 100
	assistantTextLimit  = 24000
	assistantTaskLimit  = 100
	assistantSeriesTail = 12
)

func schemaObject(properties map[string]any, required ...string) map[string]any {
	out := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func schemaString(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func argString(args map[string]any, key string) string {
	value, ok := args[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return fmt.Sprintf("%g", typed)
	case bool:
		return fmt.Sprintf("%t", typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}

func truncateToolOutput(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	cut := text[:maxBytes]
	for len(cut) > 0 && cut[len(cut)-1]&0xC0 == 0x80 {
		cut = cut[:len(cut)-1]
	}
	return cut + "\n…[truncated; narrow the request for more]"
}

// normalizeAssistantKind maps user/model aliases to a viewDef key.
func normalizeAssistantKind(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "vm", "vms", "virtual machine", "virtual machines", "virtual-machine":
		return "vms", nil
	case "host", "hosts", "server", "servers":
		return "hosts", nil
	case "pool", "pools":
		return "pools", nil
	case "sr", "srs", "storage", "storage repository", "storage repositories", "repository", "repositories":
		return "srs", nil
	case "network", "networks":
		return "networks", nil
	case "task", "tasks":
		return "tasks", nil
	default:
		return "", errors.New(trf("unknown resource kind %q; use VM, Host, Pool, SR, Network or Task", value))
	}
}

func assistantKindLabel(key string) string {
	switch key {
	case "vms":
		return "VM"
	case "hosts":
		return "Host"
	case "pools":
		return "Pool"
	case "srs":
		return "SR"
	case "networks":
		return "Network"
	case "tasks":
		return "Task"
	default:
		return key
	}
}

func assistantUserLabel(user xo.User) string {
	label := user.DisplayName()
	contact := user.Email
	if contact == "" {
		contact = user.Username
	}
	if contact != "" && !strings.EqualFold(label, contact) {
		label += " <" + contact + ">"
	}
	return label
}

func assistantIsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		switch index {
		case 8, 13, 18, 23:
			if char != '-' {
				return false
			}
		default:
			if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
				return false
			}
		}
	}
	return true
}

func assistantMatchUser(users []xo.User, query string) (xo.User, bool) {
	query = strings.TrimSpace(query)
	for _, user := range users {
		for _, candidate := range []string{user.ID, user.Email, user.Username, user.Name} {
			if candidate != "" && strings.EqualFold(candidate, query) {
				return user, true
			}
		}
	}
	return xo.User{}, false
}

func assistantCurrentUser(ctx context.Context, client *xo.Client, current xo.User) (xo.User, error) {
	if current.ID != "" || current.Email != "" || current.Username != "" || current.Name != "" {
		return current, nil
	}
	if client == nil {
		return xo.User{}, errors.New(tr("not connected to Xen Orchestra"))
	}
	return client.Me(ctx)
}

func assistantKnownUsers(ctx context.Context, client *xo.Client, current xo.User) ([]xo.User, error) {
	users := make([]xo.User, 0, 8)
	if current.ID != "" || current.Email != "" || current.Username != "" || current.Name != "" {
		users = append(users, current)
	}
	if client == nil {
		return users, nil
	}
	listed, err := client.Users(ctx)
	if err != nil {
		return users, err
	}
	seen := make(map[string]bool, len(users)+len(listed))
	for _, user := range users {
		if user.ID != "" {
			seen[user.ID] = true
		}
	}
	for _, user := range listed {
		if user.ID == "" || seen[user.ID] {
			continue
		}
		seen[user.ID] = true
		users = append(users, user)
	}
	return users, nil
}

func assistantOwnerLabels(ctx context.Context, client *xo.Client, current xo.User) map[string]string {
	labels := map[string]string{}
	users, _ := assistantKnownUsers(ctx, client, current)
	for _, user := range users {
		if user.ID != "" {
			labels[user.ID] = assistantUserLabel(user)
		}
	}
	return labels
}

func resolveAssistantOwner(ctx context.Context, client *xo.Client, current xo.User, value string) (xo.User, error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "me") || strings.EqualFold(value, "current") {
		user, err := assistantCurrentUser(ctx, client, current)
		if err != nil {
			return xo.User{}, err
		}
		if user.ID == "" {
			return xo.User{}, errors.New(tr("the current Xen Orchestra account has no user identifier"))
		}
		return user, nil
	}
	users, err := assistantKnownUsers(ctx, client, current)
	if user, ok := assistantMatchUser(users, value); ok {
		return user, nil
	}
	if assistantIsUUID(value) {
		return xo.User{ID: value}, nil
	}
	if err != nil {
		return xo.User{}, fmt.Errorf("%s: %w", trf("cannot resolve user %q", value), err)
	}
	return xo.User{}, errors.New(trf("unknown user %q; use get_current_user or list_users", value))
}

type assistantResource struct {
	Key        string
	Label      string
	Collection string
	ID         string
	Name       string
	PoolID     string
}

func findAssistantResource(inv *xo.Inventory, kind, selector string) (assistantResource, error) {
	if inv == nil {
		return assistantResource{}, errors.New(tr("no inventory snapshot is available yet"))
	}
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return assistantResource{}, errors.New(tr("name is required"))
	}
	key, err := normalizeAssistantKind(kind)
	if err != nil {
		return assistantResource{}, err
	}
	matches := make([]assistantResource, 0, 2)
	add := func(id, name, poolID string) {
		if strings.EqualFold(id, selector) || strings.EqualFold(name, selector) {
			matches = append(matches, assistantResource{
				Key: key, Label: assistantKindLabel(key), Collection: key,
				ID: id, Name: name, PoolID: poolID,
			})
		}
	}
	switch key {
	case "vms":
		for _, vm := range inv.VMs {
			add(vm.ID, vm.Name, vm.Pool)
		}
	case "hosts":
		for _, host := range inv.Hosts {
			add(host.ID, host.Name, host.Pool)
		}
	case "pools":
		for _, pool := range inv.Pools {
			add(pool.ID, pool.Name, pool.ID)
		}
	case "srs":
		for _, sr := range inv.SRs {
			add(sr.ID, sr.Name, sr.Pool)
		}
	case "networks":
		for _, network := range inv.Networks {
			add(network.ID, network.Name, network.Pool)
		}
	case "tasks":
		for _, task := range inv.Tasks {
			add(task.ID, xo.TaskTitle(task), xo.TaskPool(inv, task))
		}
	}
	switch len(matches) {
	case 0:
		return assistantResource{}, errors.New(trf("no %s named or identified by %q in the current inventory", tr(assistantKindLabel(key)), selector))
	case 1:
		return matches[0], nil
	default:
		// Prefer an exact identifier match when a name collides with another ID.
		for _, m := range matches {
			if m.ID == selector {
				return m, nil
			}
		}
		return assistantResource{}, errors.New(trf("%s %q is ambiguous; use the exact identifier", tr(assistantKindLabel(key)), selector))
	}
}

func resolveAssistantPool(inv *xo.Inventory, args map[string]any, current string) (poolID, scope string, explicit bool, err error) {
	value := strings.TrimSpace(argString(args, "pool"))
	if value == "" {
		if current == "" {
			return "", tr("all pools"), false, nil
		}
		name := current
		if inv != nil {
			if resolved := inv.PoolName(current); resolved != "" {
				name = resolved
			}
		}
		return current, trf("pool %s", name), false, nil
	}
	if value == "*" || strings.EqualFold(value, "all") {
		return "", tr("all pools"), true, nil
	}
	if inv != nil {
		if _, ok := inv.Pool(value); ok {
			name := inv.PoolName(value)
			if name == "" {
				name = value
			}
			return value, trf("pool %s", name), true, nil
		}
		for _, pool := range inv.Pools {
			if strings.EqualFold(pool.Name, value) {
				return pool.ID, trf("pool %s", pool.Name), true, nil
			}
		}
	}
	return "", "", true, errors.New(trf("unknown pool %q", value))
}

func inventorySnapshotText(inv *xo.Inventory, poolID, scope string) string {
	snap := xo.SnapshotFor(inv, poolID)
	var b strings.Builder
	fmt.Fprintf(&b, "Scope: %s\n", scope)
	fmt.Fprintf(&b, "VMs: %d total (%d running, %d halted, %d paused/suspended), %s vCPUs allocated, %s memory allocated\n",
		snap.VMsTotal, snap.VMsRunning, snap.VMsHalted, snap.VMsPaused,
		xo.FormatVCPUs(snap.VCPUsAllocated), xo.FormatBytes(snap.MemAllocated))
	fmt.Fprintf(&b, "Hosts: %d online / %d total, %s cores, %s memory total\n",
		snap.HostsOnline, snap.HostsTotal, xo.FormatVCPUs(snap.HostCores), xo.FormatBytes(snap.MemHostTotal))
	if snap.SRTotal > 0 {
		fmt.Fprintf(&b, "Storage: %s used of %s (%s)\n",
			xo.FormatBytes(snap.SRUsed), xo.FormatBytes(snap.SRTotal),
			xo.FormatPercent(xo.UsagePercent(snap.SRUsed, snap.SRTotal)))
	}
	fmt.Fprintf(&b, "Pools: %d\n", snap.Pools)
	if len(snap.HostRows) > 0 {
		b.WriteString("\nHosts:\n")
		for _, host := range snap.HostRows {
			state := "offline"
			if host.Online {
				state = "online"
			}
			if !host.Enabled {
				state += ", disabled"
			}
			line := fmt.Sprintf("- %s (%s): %s, %d VMs, memory %s", host.Name, host.Pool, state, host.VMs, xo.FormatPercent(host.MemPct))
			if host.HasCPU {
				line += fmt.Sprintf(", CPU %s", xo.FormatPercent(host.CPUPct))
			}
			b.WriteString(line + "\n")
		}
	}
	if len(snap.Attention) == 0 {
		b.WriteString("\nAttention list: nothing flagged.\n")
	} else {
		b.WriteString("\nAttention list:\n")
		for _, problem := range snap.Attention {
			fmt.Fprintf(&b, "- [%s] %s", problem.Kind, problem.Name)
			if problem.Pool != "" {
				fmt.Fprintf(&b, " (%s)", problem.Pool)
			}
			fmt.Fprintf(&b, ": %s\n", problem.Reason)
		}
	}
	return truncateToolOutput(b.String(), assistantTextLimit)
}

func tableText(inv *xo.Inventory, key, poolID string, ownerLabels map[string]string, ownerFilter string) (string, error) {
	def, table, ok := tableFor(key, inv, poolID)
	if !ok {
		return "", errors.New(trf("unknown resource kind %q", key))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d row(s)", def.Label, len(table.Rows))
	if table.Summary != "" {
		fmt.Fprintf(&b, " · %s", table.Summary)
	}
	if ownerFilter != "" {
		fmt.Fprintf(&b, " · creator: %s", ownerFilter)
	}
	b.WriteString("\n")
	headers := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		headers[i] = column.Title
	}
	if key == "vms" {
		headers = append(headers, "Creator")
	}
	b.WriteString(strings.Join(headers, "\t"))
	b.WriteString("\n")
	shown := 0
	for _, row := range table.Rows {
		if shown >= assistantListLimit {
			break
		}
		cells := make([]string, len(row.Cells))
		for i, cell := range row.Cells {
			text := strings.ReplaceAll(cell.Text, "\n", " ")
			text = strings.ReplaceAll(text, "\t", " ")
			cells[i] = text
		}
		if key == "vms" {
			cells = append(cells, vmCreatorText(inv, row.ID, ownerLabels))
		}
		b.WriteString(strings.Join(cells, "\t"))
		b.WriteString("\n")
		shown++
	}
	if len(table.Rows) > shown {
		fmt.Fprintf(&b, "… %d more row(s) not shown.\n", len(table.Rows)-shown)
	}
	return truncateToolOutput(b.String(), assistantTextLimit), nil
}

func vmCreatorText(inv *xo.Inventory, vmID string, ownerLabels map[string]string) string {
	vm, ok := inv.VM(vmID)
	if !ok || vm.Creation.User == "" {
		return "no creator (imported/legacy)"
	}
	if label := ownerLabels[vm.Creation.User]; label != "" {
		return label
	}
	return vm.Creation.User
}

func statsText(stats xo.Stats) string {
	var b strings.Builder
	if !stats.Available && len(stats.CPU) == 0 && len(stats.Memory) == 0 {
		b.WriteString("No live statistics available for this object in its current state.\n")
		return b.String()
	}
	if len(stats.CPU) > 0 {
		fmt.Fprintf(&b, "CPU: %s (latest of %d samples, interval %s)\n",
			xo.FormatPercent(stats.CPUPercent), len(stats.CPU), stats.Interval)
		tail := stats.CPU
		if len(tail) > assistantSeriesTail {
			tail = tail[len(tail)-assistantSeriesTail:]
		}
		parts := make([]string, 0, len(tail))
		for _, sample := range tail {
			parts = append(parts, fmt.Sprintf("%s=%s", sample.T.Format("15:04"), xo.FormatPercent(sample.V)))
		}
		b.WriteString("  recent CPU: " + strings.Join(parts, ", ") + "\n")
	}
	if stats.MemTotal > 0 {
		if len(stats.Memory) > 0 {
			fmt.Fprintf(&b, "Memory: %s used of %s (%s), %d samples\n",
				xo.FormatBytes(stats.MemUsed), xo.FormatBytes(stats.MemTotal),
				xo.FormatPercent(xo.UsagePercent(stats.MemUsed, stats.MemTotal)), len(stats.Memory))
		} else {
			fmt.Fprintf(&b, "Memory: %s allocated; guest memory usage is not reported\n", xo.FormatBytes(stats.MemTotal))
		}
	}
	return b.String()
}

// buildAssistantTools wires the agent tools to the Xen Orchestra client and
// inventory snapshot captured at the start of a turn. Every tool is read-only:
// XOboard never exposes lifecycle actions to the model.
func (a *App) buildAssistantTools(client *xo.Client, inv *xo.Inventory, currentPool string) []ai.Tool {
	currentUser := a.user
	requireClient := func() error {
		if client == nil {
			return errors.New(tr("not connected to Xen Orchestra"))
		}
		return nil
	}
	requireInventory := func() error {
		if inv == nil {
			return errors.New(tr("the inventory has not loaded yet"))
		}
		return nil
	}

	return []ai.Tool{
		{
			Name:        "get_current_user",
			Description: "Get the connected Xen Orchestra account with its user UUID, display name, username, email and permission. Use this UUID to compare with a VM's creation.user field or pass owner=\"me\" to list_resources.",
			Parameters:  schemaObject(map[string]any{}),
			Summarize: func(args map[string]any) string {
				return tr("Read the current Xen Orchestra account")
			},
			Validate: func(args map[string]any) error {
				return nil
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				user, err := assistantCurrentUser(ctx, client, currentUser)
				if err != nil {
					return "", err
				}
				var b strings.Builder
				b.WriteString("Current Xen Orchestra account:\n")
				fmt.Fprintf(&b, "ID: %s\n", user.ID)
				fmt.Fprintf(&b, "Name: %s\n", user.DisplayName())
				fmt.Fprintf(&b, "Username: %s\n", user.Username)
				fmt.Fprintf(&b, "Email: %s\n", user.Email)
				fmt.Fprintf(&b, "Permission: %s\n", user.Permission)
				b.WriteString("VM ownership: a VM's creator is creation.user, which stores this user UUID. VMs without a creation block (for example imports) have no recorded creator.")
				return strings.TrimSpace(b.String()), nil
			},
		},
		{
			Name:        "list_users",
			Description: "List Xen Orchestra user accounts visible to the current account (id, display name, username, email, permission), to resolve VM creation.user UUIDs to people. May require administrator permission.",
			Parameters:  schemaObject(map[string]any{}),
			Summarize: func(args map[string]any) string {
				return tr("List Xen Orchestra users")
			},
			Validate: func(args map[string]any) error {
				return requireClient()
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				users, err := client.Users(ctx)
				if err != nil {
					return "", err
				}
				if len(users) == 0 {
					return "No Xen Orchestra user accounts are visible.", nil
				}
				var b strings.Builder
				fmt.Fprintf(&b, "Xen Orchestra users (%d):\n", len(users))
				b.WriteString("id\tname\tusername\temail\tpermission\n")
				for _, user := range users {
					fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n",
						user.ID, user.DisplayName(), user.Username, user.Email, user.Permission)
				}
				return truncateToolOutput(b.String(), assistantTextLimit), nil
			},
		},
		{
			Name:        "get_overview",
			Description: "Get the Xen Orchestra overview: VM, host, storage and pool counts, host CPU/memory, and the attention list of hosts, storage or VMs needing attention. Optionally filter to one pool.",
			Parameters: schemaObject(map[string]any{
				"pool": schemaString(`Pool name or identifier, "*" for all pools, or omit to use the pool selected in the app.`),
			}),
			Summarize: func(args map[string]any) string {
				_, scope, _, _ := resolveAssistantPool(inv, args, currentPool)
				return trf("Read the infrastructure overview (%s)", scope)
			},
			Validate: func(args map[string]any) error {
				if err := requireInventory(); err != nil {
					return err
				}
				_, _, _, err := resolveAssistantPool(inv, args, currentPool)
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				poolID, scope, _, err := resolveAssistantPool(inv, args, currentPool)
				if err != nil {
					return "", err
				}
				return inventorySnapshotText(inv, poolID, scope), nil
			},
		},
		{
			Name:        "list_resources",
			Description: "List VMs, hosts, pools, storage repositories (SRs), networks or tasks from the current inventory with their status and key columns. VM rows include their creator (creation.user); use owner=\"me\" or a user id/email/username to filter VMs created by one account. Imported or legacy VMs have no recorded creator.",
			Parameters: schemaObject(map[string]any{
				"kind":  schemaString("Resource kind: VM, Host, Pool, SR, Network or Task."),
				"pool":  schemaString(`Pool name or identifier, "*" for all pools, or omit to use the pool selected in the app.`),
				"owner": schemaString(`VM creator filter: "me" for the connected account, or a user id, email or username. Only valid with kind VM; imported VMs have no creator.`),
			}, "kind"),
			Summarize: func(args map[string]any) string {
				_, scope, _, _ := resolveAssistantPool(inv, args, currentPool)
				summary := trf("List %s (%s)", argString(args, "kind"), scope)
				if owner := argString(args, "owner"); owner != "" {
					summary += trf(" created by %s", owner)
				}
				return summary
			},
			Validate: func(args map[string]any) error {
				if err := requireInventory(); err != nil {
					return err
				}
				key, err := normalizeAssistantKind(argString(args, "kind"))
				if err != nil {
					return err
				}
				if argString(args, "owner") != "" && key != "vms" {
					return errors.New(tr("owner filter is only supported for VM"))
				}
				_, _, _, err = resolveAssistantPool(inv, args, currentPool)
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				key, err := normalizeAssistantKind(argString(args, "kind"))
				if err != nil {
					return "", err
				}
				poolID, _, _, err := resolveAssistantPool(inv, args, currentPool)
				if err != nil {
					return "", err
				}
				if key != "vms" {
					return tableText(inv, key, poolID, nil, "")
				}
				ownerLabels := assistantOwnerLabels(ctx, client, currentUser)
				ownerID := ""
				ownerLabel := ""
				if ownerArg := argString(args, "owner"); ownerArg != "" {
					owner, err := resolveAssistantOwner(ctx, client, currentUser, ownerArg)
					if err != nil {
						return "", err
					}
					ownerID = owner.ID
					ownerLabel = assistantUserLabel(owner)
					ownerLabels[ownerID] = ownerLabel
				}
				scoped := inv
				if ownerID != "" {
					filtered := *inv
					filtered.VMs = make([]xo.VM, 0)
					for _, vm := range inv.VMs {
						if strings.EqualFold(vm.Creation.User, ownerID) {
							filtered.VMs = append(filtered.VMs, vm)
						}
					}
					scoped = &filtered
				}
				return tableText(scoped, "vms", poolID, ownerLabels, ownerLabel)
			},
		},
		{
			Name:        "get_resource",
			Description: "Fetch the full raw JSON record of one VM, host, pool, storage repository, network or task by name or identifier. Use it to inspect configuration fields the summary tools do not include.",
			Parameters: schemaObject(map[string]any{
				"kind": schemaString("Resource kind: VM, Host, Pool, SR, Network or Task."),
				"name": schemaString("Object name or identifier."),
			}, "kind", "name"),
			Summarize: func(args map[string]any) string {
				return trf("Read %s %s", argString(args, "kind"), argString(args, "name"))
			},
			Validate: func(args map[string]any) error {
				if err := requireClient(); err != nil {
					return err
				}
				if err := requireInventory(); err != nil {
					return err
				}
				if _, err := normalizeAssistantKind(argString(args, "kind")); err != nil {
					return err
				}
				_, err := findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				resource, err := findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				if err != nil {
					return "", err
				}
				_, raw, err := client.ObjectRaw(ctx, resource.Collection, resource.ID)
				if err != nil {
					return "", err
				}
				var b strings.Builder
				fmt.Fprintf(&b, "%s %s (%s)", resource.Label, resource.Name, resource.ID)
				if resource.Key == "vms" {
					if vm, ok := inv.VM(resource.ID); ok {
						if vm.Creation.User == "" {
							b.WriteString("\ncreator: no creation record (imported or legacy VM)")
						} else {
							labels := assistantOwnerLabels(ctx, client, currentUser)
							creator := vm.Creation.User
							if label := labels[vm.Creation.User]; label != "" {
								creator = label
							}
							fmt.Fprintf(&b, "\ncreator: %s", creator)
							if vm.Creation.Date != "" {
								fmt.Fprintf(&b, " · created: %s", vm.Creation.Date)
							}
							if vm.Creation.Template != "" {
								fmt.Fprintf(&b, " · template: %s", vm.Creation.Template)
							}
						}
					}
				}
				b.WriteString("\n```json\n")
				b.WriteString(truncateToolOutput(string(raw), assistantTextLimit))
				b.WriteString("\n```")
				return b.String(), nil
			},
		},
		{
			Name:        "get_stats",
			Description: "Read the live XAPI CPU and memory statistics of one VM or host by name or identifier, including the latest values and recent samples used by the charts.",
			Parameters: schemaObject(map[string]any{
				"kind": schemaString("Resource kind: VM or Host."),
				"name": schemaString("Object name or identifier."),
			}, "kind", "name"),
			Summarize: func(args map[string]any) string {
				return trf("Read live stats of %s %s", argString(args, "kind"), argString(args, "name"))
			},
			Validate: func(args map[string]any) error {
				key, err := normalizeAssistantKind(argString(args, "kind"))
				if err != nil {
					return err
				}
				if key != "vms" && key != "hosts" {
					return errors.New(tr("get_stats only supports VM and Host"))
				}
				if err := requireClient(); err != nil {
					return err
				}
				if err := requireInventory(); err != nil {
					return err
				}
				_, err = findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				key, err := normalizeAssistantKind(argString(args, "kind"))
				if err != nil {
					return "", err
				}
				resource, err := findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				if err != nil {
					return "", err
				}
				var stats xo.Stats
				if key == "vms" {
					stats, err = client.VMStats(ctx, resource.ID)
				} else {
					stats, err = client.HostStats(ctx, resource.ID)
				}
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s %s live statistics\n%s", resource.Label, resource.Name, statsText(stats)), nil
			},
		},
		{
			Name:        "get_vm_devices",
			Description: "List the attached virtual disks and network interfaces of one VM, resolving storage repository and network names from the inventory.",
			Parameters: schemaObject(map[string]any{
				"name": schemaString("VM name or identifier."),
			}, "name"),
			Summarize: func(args map[string]any) string {
				return trf("Read devices of VM %s", argString(args, "name"))
			},
			Validate: func(args map[string]any) error {
				if err := requireClient(); err != nil {
					return err
				}
				if err := requireInventory(); err != nil {
					return err
				}
				_, err := findAssistantResource(inv, "vms", argString(args, "name"))
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				resource, err := findAssistantResource(inv, "vms", argString(args, "name"))
				if err != nil {
					return "", err
				}
				vm, ok := inv.VM(resource.ID)
				if !ok {
					return "", errors.New(trf("VM %q is no longer in the inventory", resource.Name))
				}
				var b strings.Builder
				fmt.Fprintf(&b, "VM %s (%s)\n", vm.Name, vm.ID)
				disks, diskErr := client.VMDisks(ctx, vm.ID)
				if diskErr != nil {
					fmt.Fprintf(&b, "Disks: unavailable: %v\n", diskErr)
				} else if len(disks) == 0 {
					b.WriteString("Disks: none attached.\n")
				} else {
					b.WriteString("Disks:\n")
					for _, disk := range disks {
						sr := disk.SR
						if name := inv.SRName(disk.SR); name != "" {
							sr = name
						}
						size := disk.VirtualSize
						if size <= 0 {
							size = disk.Size
						}
						state := ""
						if disk.ReadOnly {
							state += ", read-only"
						}
						if disk.Missing {
							state += ", missing"
						}
						fmt.Fprintf(&b, "- %s: type=%s, SR=%s, size=%s, usage=%s%s\n",
							disk.Name, disk.Type, sr, xo.FormatBytes(size), xo.FormatBytes(disk.Usage), state)
					}
				}
				if len(vm.VIFs) == 0 {
					b.WriteString("Network interfaces: none attached.\n")
				} else {
					b.WriteString("Network interfaces:\n")
					for _, id := range vm.VIFs {
						vif, err := client.VIF(ctx, id)
						if err != nil {
							fmt.Fprintf(&b, "- %s: unavailable: %v\n", id, err)
							continue
						}
						network := vif.Network
						if name := inv.NetworkName(vif.Network); name != "" {
							network = name
						}
						attached := "detached"
						if vif.CurrentlyAttached {
							attached = "attached"
						}
						fmt.Fprintf(&b, "- device=%s, MAC=%s, network=%s, MTU=%s, state=%s\n",
							vif.Device, vif.MAC, network, xo.FormatVCPUs(vif.MTU), attached)
					}
				}
				if len(vm.Addresses) > 0 {
					b.WriteString("Guest addresses:\n")
					keys := make([]string, 0, len(vm.Addresses))
					for key := range vm.Addresses {
						keys = append(keys, key)
					}
					sort.Strings(keys)
					for _, key := range keys {
						fmt.Fprintf(&b, "- %s: %s\n", key, vm.Addresses[key])
					}
				}
				return truncateToolOutput(b.String(), assistantTextLimit), nil
			},
		},
		{
			Name:        "open_resource",
			Description: "Open an object's inspector in the XOboard UI by selecting its list row. This only navigates the interface; the conversation stays open in the Assistant tab.",
			Parameters: schemaObject(map[string]any{
				"kind": schemaString("Resource kind: VM, Host, Pool, SR, Network or Task."),
				"name": schemaString("Object name or identifier."),
			}, "kind", "name"),
			Summarize: func(args map[string]any) string {
				return trf("Open %s %s in XOboard", argString(args, "kind"), argString(args, "name"))
			},
			Validate: func(args map[string]any) error {
				if err := requireInventory(); err != nil {
					return err
				}
				_, err := findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				resource, err := findAssistantResource(inv, argString(args, "kind"), argString(args, "name"))
				if err != nil {
					return "", err
				}
				fyne.Do(func() {
					if a.client == nil {
						return
					}
					a.openObjectByID(resource.Key, resource.ID)
				})
				return fmt.Sprintf("Opening %s %s in XOboard.", resource.Label, resource.Name), nil
			},
		},
		{
			Name:        "navigate",
			Description: "Change the main view of XOboard: overview, vms, hosts, pools, srs (storage), networks or tasks. Optionally change the active pool filter and type a text filter into the visible resource list filter field. VM list filters match creator names, tags, pools and object names.",
			Parameters: schemaObject(map[string]any{
				"view":   schemaString("View to open: overview, vms, hosts, pools, srs, networks or tasks."),
				"pool":   schemaString(`Pool name or identifier, "*" for all pools. Omit to keep the current pool filter.`),
				"filter": schemaString(`Optional text for the resource list filter field (only for resource list views). Omit to clear no existing filter.`),
			}, "view"),
			Summarize: func(args map[string]any) string {
				summary := trf("Open the %s view", argString(args, "view"))
				if filter := argString(args, "filter"); filter != "" {
					summary += trf(" filtered by %s", filter)
				}
				return summary
			},
			Validate: func(args map[string]any) error {
				value := strings.ToLower(strings.TrimSpace(argString(args, "view")))
				if value == "" {
					return errors.New(tr("view is required"))
				}
				if argString(args, "filter") != "" && value == "overview" {
					return errors.New(tr("filter requires a resource list view"))
				}
				if value == "overview" {
					return nil
				}
				_, err := normalizeAssistantKind(value)
				return err
			},
			Run: func(ctx context.Context, args map[string]any) (string, error) {
				value := strings.ToLower(strings.TrimSpace(argString(args, "view")))
				viewKey := "overview"
				if value != "overview" {
					key, err := normalizeAssistantKind(value)
					if err != nil {
						return "", err
					}
					viewKey = key
				}
				poolArg := strings.TrimSpace(argString(args, "pool"))
				poolID := ""
				if poolArg != "" {
					resolved, _, _, err := resolveAssistantPool(inv, args, currentPool)
					if err != nil {
						return "", err
					}
					poolID = resolved
				}
				filterText := strings.TrimSpace(argString(args, "filter"))
				fyne.Do(func() {
					if a.client == nil {
						return
					}
					if poolArg != "" {
						a.setPool(poolID)
					}
					a.selectView(viewKey)
					if viewKey != "overview" && filterText != "" && a.list != nil {
						a.list.SetFilter(filterText)
					}
				})
				message := fmt.Sprintf("Opened the %s view.", value)
				if filterText != "" {
					message += fmt.Sprintf(" Applied the UI filter %q.", filterText)
				}
				return message, nil
			},
		},
	}
}

// assistantContextNote gives the model a compact snapshot of what the
// operator is looking at. It is appended to the system prompt for each turn.
func (a *App) assistantContextNote() string {
	var parts []string
	if a.server != "" {
		server := "Xen Orchestra server: " + a.server
		if a.user.ID != "" || a.user.Name != "" || a.user.Username != "" || a.user.Email != "" {
			server += ", account: " + a.user.DisplayName()
			details := make([]string, 0, 4)
			if a.user.ID != "" {
				details = append(details, "id "+a.user.ID)
			}
			if a.user.Username != "" {
				details = append(details, "username "+a.user.Username)
			}
			if a.user.Email != "" {
				details = append(details, "email "+a.user.Email)
			}
			if a.user.Permission != "" {
				details = append(details, "permission "+a.user.Permission)
			}
			if len(details) > 0 {
				server += " (" + strings.Join(details, ", ") + ")"
			}
		}
		parts = append(parts, server)
	}
	parts = append(parts, "VM ownership: creation.user stores the creator's user UUID; VMs without creation (for example imports) have no recorded creator. Use owner=\"me\" in list_resources to list VMs created by the connected account.")
	if a.poolID == "" {
		parts = append(parts, "pool filter: all pools")
	} else {
		parts = append(parts, "pool filter: "+a.poolName())
	}
	view := "Overview"
	switch {
	case a.onOverview:
		view = "Overview"
	case a.currentKey != "":
		if def, ok := viewByKey(a.currentKey); ok {
			view = def.Label
		} else {
			view = a.currentKey
		}
	case a.onAssistant:
		view = "Assistant"
	}
	parts = append(parts, "active main view: "+view)
	if a.list != nil && a.currentKey != "" {
		if filter := strings.TrimSpace(a.list.FilterText()); filter != "" {
			parts = append(parts, "active list filter: "+filter)
		}
	}
	if a.dockDetailsActive && a.inspector != nil && a.inspector.kind != "" && a.inspector.row.Name != "" {
		parts = append(parts, fmt.Sprintf("inspected resource: %s %s (%s)",
			assistantKindLabel(a.inspector.kind), a.inspector.row.Name, a.inspector.kind))
	}
	if a.inv != nil {
		parts = append(parts, fmt.Sprintf("inventory snapshot: %d VMs, %d hosts, %d pools, %d storage repositories, %d networks, %d tasks",
			len(a.inv.VMs), len(a.inv.Hosts), len(a.inv.Pools), len(a.inv.SRs), len(a.inv.Networks), len(a.inv.Tasks)))
	}
	parts = append(parts, "current time: "+time.Now().Format(time.RFC3339))
	return strings.Join(parts, "\n")
}

// sortedToolNames keeps tool ordering deterministic in tests; providers
// receive the definitions sorted by the agent.
func sortedToolNames(tools []ai.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	return names
}
