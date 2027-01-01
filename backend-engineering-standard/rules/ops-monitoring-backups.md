## Monitoring & Backups

For a service that people or other systems depend on. A small internal tool needs error logs and §7.7 when its data cannot be rebuilt.

### Monitoring & Alerts (§7.6)
- **Four signals** for every API and worker: how long requests and jobs take, how many there are, how many fail, and how full it is (connection pool, queue length, age of the oldest waiting job) ([Google SRE](https://sre.google/sre-book/monitoring-distributed-systems/)).
- **Labels have few values:** the route pattern, the status, the job type; never ids, addresses or free text ([Prometheus](https://prometheus.io/docs/practices/naming/)).
- **Alert on what people notice** (errors, slow answers, work that waits too long), not on every possible cause. Each alert names the first steps to take; one that never needs action is removed.
- **Silence is an alarm too:** an alert fires when metrics stop arriving, and the monitoring sends a regular sign of life to a service outside, which reports when it stays away ([Grafana](https://grafana.com/blog/how-we-use-metamonitoring-prometheus-servers-to-monitor-all-other-prometheus-servers-at-grafana-labs)).
- Metrics are not reachable from the public internet without a login.

### Backups That Restore (§7.7)
- `SPEC.md` says how much data may be lost and how long a restore may take; the backup schedule follows from that.
- Backups run by themselves, are encrypted, and lie apart from the database server with an account that the app cannot use to delete them. Files in object storage are covered too.
- **A backup counts only after a restore:** a scheduled test restores the latest one into an empty database, checks its content and reports the time it took. A missing backup or a failed test raises an alert ([Google SRE](https://sre.google/sre-book/data-integrity/)).
