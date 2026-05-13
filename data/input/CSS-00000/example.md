# Feature: Improve patch rollout visibility

We need better visibility into how patches are rolling out across our fleet.
Currently PMs and engineers have no way to know if a patch is stuck, failing, or proceeding normally
without digging through logs manually.

Key requirements (rough):
- Dashboard or CLI showing patch rollout status per environment
- Alert/notification when rollout stalls or errors exceed threshold
- Some kind of confidence score showing rollout health
- Integration with existing deployment pipeline (Jenkins + k8s)

Open questions:
- Should this be a web dashboard or enhance the existing CLI?
- Who owns this? Infra team or product team?
- What's the SLA for rollout status accuracy (realtime vs 5 min lag)?
- Do we need historical rollout data or just current state?

Target cycle: Q3
Rough estimate from last retro: 2–3 sprints
