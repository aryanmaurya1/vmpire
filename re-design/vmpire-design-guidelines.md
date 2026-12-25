# vmpire UI Design Guidelines — v2 (LLM System Prompt)

1. **Aesthetic & Theme**: Use a crisp light-mode developer SaaS aesthetic with subtle borders, ample whitespace, and high information density.
2. **Auth & Login Framing**: Pair a brand/cluster context panel (active nodes, VM count, default auth hint) with a focused sign-in card and top-bar theme toggle.
3. **Global Navigation**: Keep a slim top bar with brand mark, breadcrumb trail (`VMs / <ns> / <name>`), dark-mode toggle, and utility actions.
4. **Cluster Telemetry**: Lead fleet views with live summary pills (Running, Starting/Error, Total VMs, Node) and quick namespace filter chips.
5. **Fleet Views (Table & Cards)**: Default to a dense, sortable table; when rendering cards, keep aligned metadata, primary IP copy inline, and secondary CIDRs tucked.
6. **Status Semantics**: Reserve emerald for Running/Ready, amber for Starting/warnings, and red for CrashLoopBackOff or destructive states.
7. **VM Detail Hierarchy**: Pair a compact hero header (metadata chips + labeled power/console actions) with tabbed views and a 2-column overview.
8. **Above-the-Fold Diagnostics**: Place Conditions (Ready, LiveMigratable, AgentConnected) beside Overview and Compute/Sizing without burying failures.
9. **Network & Storage Clarity**: Present interfaces and disks in clean tables showing bus/driver, storage class, binding state, and copyable IPs.
10. **Provisioning Layout**: Use a wide two-column modal with grouped inputs on the left and a live Kubernetes resource preview rail on the right.
11. **Form Controls & Footer**: Prefer toggle switches over checkboxes for options, surface auth/security notes, and anchor Cancel/Submit in a sticky footer.
12. **Console Chrome**: Attach a slim status-and-action toolbar directly above VNC/Serial viewports (resolution, latency, keys, clipboard, reconnect).
13. **Destructive Safety**: Visually separate Delete/Disconnect actions and require confirmation or overflow menus before mutating live workloads.