## 0.15.0 (December 21, 2026)

NOTES:

* **Actions:** All actions now wait until Komodo has finished the job, for up to one hour, and fail if the job fails or is cancelled. Before, they returned as soon as Komodo accepted the request, so a failed deploy, build or procedure was reported as success. Applies to `komodo_action`, `komodo_alerter`, `komodo_build`, `komodo_deployment`, `komodo_procedure`, `komodo_repo`, `komodo_resource_sync`, `komodo_server` and `komodo_stack`. An apply that runs actions can therefore take longer, and can now report failures that used to go unnoticed.

ENHANCEMENTS:

* **`komodo_stack` action:** Added `force_recreate_enabled`, `auto_pull_enabled` and `destroy_mode_enabled` to `deploy` and `deploy_if_changed`. They override the stack's settings for that run only, for example to recreate the containers once without changing the stack. Unset, the stack's settings apply. Requires Komodo 2.4; older versions ignore them.
* **`komodo_api_key` resource:** Changing `name` now renames the key in place on Komodo 2.4 or later, keeping its key and secret. On older versions, or when the provider cannot read the Komodo version, the key is still replaced.

---

## 0.14.0 (December 17, 2026)

Support for new Komodo 2.3 and 2.4 options, and cancel actions.

FEATURES:

* **Actions:** Added operations that cancel a running job: `cancel` on `komodo_build`, `komodo_action`, `komodo_procedure`, `komodo_deployment` and `komodo_stack`, and `cancel_build` on `komodo_repo`. They call Komodo's `CancelBuild`, `CancelAction`, `CancelProcedure`, `CancelDeploy`, `CancelStackDeploy` and `CancelRepoBuild`. Cancelling a deployment or stack deploy requires Komodo and Periphery 2.4 or later.

ENHANCEMENTS:

* **`komodo_stack` resource / data sources:** Added `force_recreate_enabled` (default `false`), which recreates the containers on every deploy even when their configuration and image are unchanged, and `unhealthy_alerts_enabled` (default `true`), which sends alerts when a service becomes unhealthy. Both require Komodo 2.4; older versions ignore them. The `komodo_stack` and `komodo_stacks` data sources return them too.
* **`komodo_deployment` resource / data sources:** Added `custom_name` (Komodo 2.3 or later), which sets the container name instead of the deployment name, and `unhealthy_alerts_enabled` (Komodo 2.4), which sends alerts when the container becomes unhealthy. The `komodo_deployment` data source returns both, and `komodo_deployments` returns `custom_name`.
* **`komodo_api_key` resource / data source:** Added `enabled` (default `true`), to disable a key without deleting it, and `cidr_whitelist`, which limits the addresses the key can be used from. Both change in place and require Komodo 2.4.
* **`komodo_procedure` resource:** Importing a procedure no longer adds parameters that Komodo returns as null, such as the `force_recreate`, `auto_pull` and `destroy_before_deploy` overrides that Komodo 2.4 added to stack executions. Before, `ImportStateVerify` and the first plan after an import showed them as extra parameters.

DOCUMENTATION:

* **`komodo_procedure` resource:** Added a Batch Executions section that lists the `Batch*` execution types and shows how to select resources by tag with `pattern = "*"` and `tags = jsonencode([...])`.
* **`komodo_onboarding_key` resource:** Added a note that keys created on Komodo 2.4 carry a post-quantum key, so servers onboarded with them need Periphery 2.4 or later.

---

## 0.13.2 (December 17, 2026)

Fixes found by running the acceptance tests against Komodo Core 2.4.

NOTES:

* **`komodo_network` resource:** Destroying a `komodo_network` now deletes the Docker network on the server. To stop managing a network without deleting it, remove it from state with `terraform state rm` or a `removed` block instead.

BUG FIXES:

* **`komodo_network` resource:** Destroying the resource now removes the network from the server. It used to only drop it from state and left the network behind, so repeated create/destroy cycles could exhaust Docker's address pools ("could not find an available, non-overlapping IPv4 address pool"). If earlier versions left several networks with the same name, destroying removes all of them.
* **`komodo_network` resource:** Creating a network whose name is already in use on the server now fails with an error that names the import ID, instead of adding a second network with the same name.
* **`komodo_network` and `komodo_swarm_secret` resources:** Operations that Komodo accepts but that then fail on the server, for example creating a secret on a swarm without manager servers, now report Komodo's error. They used to be treated as successful.

---

## 0.13.1 (December 17, 2026)

Compatibility fixes for Komodo Core 2.3 and 2.4.

BUG FIXES:

* **Data sources and `komodo_terminal`:** Komodo 2.3 paginates resource lists with a default of 50 items. List data sources (`komodo_stacks`, `komodo_deployments`, `komodo_builds`, `komodo_servers`, `komodo_swarms`, `komodo_repos`, `komodo_procedures`, `komodo_actions`, `komodo_alerters`, `komodo_builders`, `komodo_resource_syncs`, `komodo_terminals`) now return all results instead of the first 50. `komodo_networks` now covers all servers, `komodo_builds` and `komodo_resource_syncs` resolve repos beyond the first 50, and `komodo_terminal` no longer treats a terminal past the first page as deleted.
* **`komodo_builder` resource / data source:** Server builders no longer fail with "Provider produced inconsistent result after apply" on Komodo 2.3 and later, which replaced `server_id` with `server_ids`.
* **`komodo_builder` resource:** URL builders with a `passkey` no longer fail with "Provider produced inconsistent result after apply" on Komodo 2.4, which removed passkey authentication and no longer returns it.

ENHANCEMENTS:

* **`komodo_builder` resource / data source:** Added `server_config.server_ids` for Server builders that use several servers; builds overflow to later servers as needed. Requires Komodo 2.3 or later. `server_id` and `server_ids` conflict; whichever is not set reflects the other.

DEPRECATIONS:

* **`komodo_builder` resource:** `url_config.passkey` is deprecated. Komodo 2.4 removed Periphery passkey authentication; use `periphery_public_key` instead.

---

## 0.13.0 (December 10, 2026)

FEATURES:

* **`komodo_swarm_secret` resource:** New resource for managing Docker Swarm secrets on a Komodo swarm. Changing `data` rotates the secret in place; changing `name`, `driver`, `template_driver` or `labels` recreates it. Existing secrets can be imported with `swarm:name`. Contributed by @jarneson33 ([#17](https://github.com/sebastianfs82/terraform-provider-komodo/pull/17), [#26](https://github.com/sebastianfs82/terraform-provider-komodo/pull/26)).

ENHANCEMENTS:

* **`komodo_stack` resource / data sources:** Added `additional_env_files`, a list of env files relative to the run directory that Komodo passes to `docker compose` via `--env-file`. Komodo reads the files at deploy time, so changes to them are picked up on redeploy without a Terraform apply ([#22](https://github.com/sebastianfs82/terraform-provider-komodo/issues/22)).
* **Provider:** `terraform plan` now works when the provider's endpoint or credentials depend on resources that are not created yet, such as the VM that will run Komodo Core. Validation and the version check run once the values are known during apply. Data sources need `depends_on` on the resource that creates Komodo; see the provider documentation ([#12](https://github.com/sebastianfs82/terraform-provider-komodo/issues/12)).

BUG FIXES:

* **`komodo_stack` resource:** Removing the `wrapper`, `auto_update` or `source` block no longer fails with "Provider produced inconsistent result after apply". Their list fields are now cleared on the server instead of being left unchanged ([#18](https://github.com/sebastianfs82/terraform-provider-komodo/issues/18)).
* **`komodo_procedure` resource:** Execution parameters that are JSON arrays or objects, such as `services = jsonencode(["web"])` for `PullStack` or `DeployStack`, are now sent as native JSON instead of a string, which Komodo rejected with a 422 error. Parameter values read back from Komodo are rendered as compact JSON, matching `jsonencode()`, and large numbers no longer read back as `1e+06` ([#20](https://github.com/sebastianfs82/terraform-provider-komodo/issues/20)).

INTERNAL:

* **Dependencies:** Bumped `terraform-plugin-log` to v0.11.0, `copywrite` to v0.25.3, and the GitHub Actions used in CI.
* **CI:** The issue comment triage workflow no longer fails on every comment.

---

## 0.12.0 (May 8, 2026)

ENHANCEMENTS:

* **`komodo_build` resource / data source:** Added `pre_build.shell_mode_enabled` boolean attribute (default `false`). When `true`, the pre-build command is passed directly to the system shell instead of being executed as a subprocess. Maps to the `shell_mode` field introduced in Komodo v2.2.0.
* **`komodo_repo` resource / data source:** Added `on_clone.shell_mode_enabled` and `on_pull.shell_mode_enabled` boolean attributes (default `false`) with the same shell-passthrough semantics as above.
* **`komodo_stack` resource / data source:** Added `pre_deploy.shell_mode_enabled` and `post_deploy.shell_mode_enabled` boolean attributes (default `false`).
* **`komodo_stack` resource / data source:** Added `auto_update.skip_services` list attribute. Services listed here are excluded from the global auto-update polling flow while still being included in manual update checks.
* **Tests:** Added acceptance and unit tests for the new `shell_mode_enabled` and `skip_services` attributes across `komodo_build`, `komodo_repo`, and `komodo_stack` resources.

---

## 0.11.0 (April 25, 2026)

BUG FIXES:

* **`komodo_action` resource:** Trailing LF or CRLF in `file_contents` no longer produces a perpetual plan diff. Values with trailing newlines are now treated as semantically equal to their trimmed equivalents.
* **`komodo_build` resource:** Trailing LF or CRLF in `labels` and `pre_build.command` no longer produces a perpetual plan diff.
* **`komodo_build` resource:** `pre_build.path` is no longer incorrectly set to `""` (empty string) in state when the attribute is absent from the config, which previously caused a "Provider produced inconsistent result after apply" error.
* **`komodo_repo` resource / data source:** Trailing LF or CRLF in `on_clone.command` and `on_pull.command` no longer produces a perpetual plan diff.
* **`komodo_resource_sync` resource:** Trailing LF or CRLF in `source.contents` no longer produces a perpetual plan diff.
* **`komodo_stack` resource / data source:** Trailing LF or CRLF in `source.contents` and `pre_deploy.command` no longer produces a perpetual plan diff.

ENHANCEMENTS:

* **`TrimmedStringType` custom type:** Introduced a new internal `TrimmedStringType` Terraform plugin framework custom type that implements `StringSemanticEquals`. Strings differing only in trailing newlines (`\n`, `\r\n`) or in CRLF vs LF line endings are treated as equivalent, preventing spurious plan diffs caused by the Komodo API normalising whitespace on write.
* **Tests:** Added acceptance and unit tests for `komodo_build`, `komodo_deployment`, `komodo_network`, `komodo_onboarding_key`, `komodo_procedure`, `komodo_repo`, `komodo_resource_sync`, `komodo_server`, `komodo_swarm`, and `komodo_terminal` resources, significantly increasing provider test coverage.

---

## 0.10.1 (April 24, 2026)

BUG FIXES:

* **Documentation:** Fixed missing subcategory groupings for `komodo_swarm`, `komodo_terminal`, and `komodo_version` docs on the Terraform Registry.
* **Documentation:** Fixed broken link for `komodo_user_group_membership` in README.

ENHANCEMENTS:

* **`patch_docs` tool:** Removed dead subcategory rules that matched no generated docs (deployment action variants, `build_run`, `action_run`, `procedure_run`, `server_prune`, `alerter_test`, `sync_run`). Added rules for `swarm`, `terminal`, and `version`.

---

## 0.10.0 (April 19, 2026)

BREAKING CHANGES:

* **Actions — complete restructuring:** All individual per-operation action resources have been replaced by a single unified action resource per resource type. A required `action` attribute selects which operation to invoke. Existing configurations must be migrated:
  * `komodo_deploy_deployment`, `komodo_destroy_deployment`, `komodo_pause_deployment`, `komodo_unpause_deployment`, `komodo_pull_deployment`, `komodo_restart_deployment`, `komodo_start_deployment`, `komodo_stop_deployment` → `komodo_deployment` action (with `action` set to `"deploy"`, `"destroy"`, etc.)
  * `komodo_stack_deploy`, `komodo_stack_deploy_if_changed`, `komodo_stack_destroy`, `komodo_stack_pause`, `komodo_stack_unpause`, `komodo_stack_pull`, `komodo_stack_restart`, `komodo_stack_run_service`, `komodo_stack_start`, `komodo_stack_stop` → `komodo_stack` action
  * `komodo_repo_build`, `komodo_repo_clone`, `komodo_repo_pull` → `komodo_repo` action
  * `komodo_server_prune_buildx`, `komodo_server_prune_containers`, `komodo_server_prune_builders`, `komodo_server_prune_images`, `komodo_server_prune_networks`, `komodo_server_prune_system`, `komodo_server_prune_volumes` → `komodo_server` action
  * `komodo_run_action` → `komodo_action` action
  * `komodo_run_build` → `komodo_build` action
  * `komodo_run_procedure` → `komodo_procedure` action
  * `komodo_run_sync` → `komodo_resource_sync` action
  * `komodo_test_alerter` → `komodo_alerter` action
* **`komodo_stack` resource / data source:**
  * The `compose` block has been merged into the `source` block. Compose file attributes (`contents`, `directory`, `file_paths`) are now sub-attributes of `source`. Configurations using a bare `compose { contents = "..." }` block must be changed to `source { contents = "..." }`.
  * `local_enabled` (previously inside `compose`) → `on_host_enabled` (inside `source`).
  * `reclone_enforced` (inside `source`) → `reclone_enabled`.
  * `destroy_enforced` → `destroy_mode_enabled`.
  * `auto_update_enabled` and `auto_update_scope` have been replaced by an `auto_update` block with `enabled` and `scope` sub-attributes.
* **`komodo_resource_sync` resource:** Flat git-source attributes (`linked_repo`, `git_provider`, `git_https`, `repo`, `branch`, `commit`, `git_account`) and file-source attributes (`files_on_host`, `file_contents`, `resource_path`) have been consolidated into a `source` block. Sub-attribute renames inside the new block: `files_on_host` → `on_host_enabled`, `file_contents` → `contents`, `resource_path` → `resource_paths`.
* **`komodo_resource_sync` resource / data source:** Sync-behaviour attributes have been renamed and restructured:
  * `files_on_host` → `on_host_enabled`, `resource_path` → `resource_paths`, `file_contents` → `contents` (data source: flat; resource: inside the new `source` block).
  * `managed`, `include_resources`, `include_variables`, `include_user_groups`, and `match_tags` replaced by a `managed_mode` block (with `enabled` and `tag_filter`) and a `scope` list attribute (values: `"resources"`, `"variables"`, `"user_groups"`).
  * `delete` → `delete_undeclared_resources_enabled`.
  * `pending_alert` → `alerts_enabled`.
* **`komodo_resource_syncs` data source:** Nested items: `managed` → `managed_mode_enabled`.
* **`komodo_build` resource / data source:**
  * `files_on_host` → `on_host_enabled`.
  * `skip_secret_interp` → `skip_secret_interpolation_enabled`.
  * `use_buildx` → `buildx_enabled` (now inside the `build` block).
  * Top-level `dockerfile_path` and inline `dockerfile` string attributes replaced by a `dockerfile` nested block with `path` and `contents` sub-attributes.
* **`komodo_network` / `komodo_networks` data sources:**
  * `created` → `created_at` (now always emitted in RFC3339 format).
  * `enable_ipv6` → `ipv6_enabled`.
* **`komodo_onboarding_key` resource / data source:** `expires` → `expires_at`.

FEATURES:

* **Unified action resources:** Nine new per-resource-type action resources (`komodo_stack`, `komodo_deployment`, `komodo_repo`, `komodo_server`, `komodo_build`, `komodo_procedure`, `komodo_action`, `komodo_resource_sync`, `komodo_alerter`) replace the previous per-operation action resources. Each accepts a required `action` attribute that selects the operation to invoke, keeping all configuration in one place.
* **`komodo_networks` data source:** New optional `server_id` attribute. When set, only networks on that server are returned; when omitted, all servers are queried as before.

---

## 0.9.0 (April 15, 2026)

BREAKING CHANGES:

* **`komodo_deployment` resource / data source:** Major schema overhaul:
  * `image.image` renamed to `image.name`.
  * `image_registry_account` removed; the registry account is now set via the new `image.account_id` attribute.
  * `redeploy_on_build` moved to `image.redeploy_enabled` (inside the `image` block).
  * `skip_secret_interp` renamed to `secret_interpolation_enabled` (semantics inverted: `true` now means interpolation **is** enabled).
  * `poll_for_updates` renamed to `poll_updates_enabled`.
  * `auto_update` renamed to `auto_update_enabled`.
  * `send_alerts` renamed to `alerts_enabled`.
  * Flat container attributes (`network`, `restart`, `command`, `replicas`, `extra_args`, `ports`, `volumes`, `environment`, `labels`, `links`) have been moved into a `container` block.
  * Termination attributes (`termination_signal`, `termination_timeout`, `term_signal_labels`) have been moved into a `termination` block with sub-attributes `signal`, `timeout`, and `signal_labels`.
* **`komodo_stack` resource:** Two changes:
  * The flat `compose_cmd_wrapper` (string) and `compose_cmd_wrapper_include` (list) attributes have been replaced by a `wrapper` block with `command` (string) and `include` (list) sub-attributes.
  * `registry.provider` and `registry.account` have been replaced by `registry.account_id` (the ID of a `komodo_registry_account` resource).
* **`komodo_server` resource:** `alerts.thresholds` has been converted from a `SingleNestedAttribute` (attribute-assignment style: `thresholds = { ... }`) to a `SingleNestedBlock` (HCL block style: `thresholds { ... }`). Existing configurations using the `=` assignment form must be updated.

FEATURES:

* **`komodo_swarm` resource:** New resource for managing Komodo Docker Swarm resources.
* **`komodo_swarm` data source:** Reads an existing Komodo Swarm by name.
* **`komodo_swarms` data source:** Lists all Komodo Swarm resources visible to the authenticated user.

BUG FIXES:

* **`komodo_api_key` resource:** Added a computed `id` attribute (equal to `key`) so that `terraform import` works with the standard resource address.
* **`komodo_user_group` resource:** `everyone_enabled = true` is now correctly applied at creation time; previously it was silently ignored because the API does not honour the field in the `CreateUserGroup` call.
* **`komodo_variables` data source:** Each item in the `variables` list now exposes an `id` attribute (equal to `name`) for use as a stable reference in `for_each` expressions.
* **`komodo_server` resource:** Alert threshold attributes now carry percentage validators (0–100). Additionally, `StatsMonitoring` is now set correctly when `alerts.enabled` is `true`, ensuring the server statistics are collected even when individual alert types are configured.

---

## 0.8.0 (April 13, 2026)

BREAKING CHANGES:

* **Configuration block syntax change across multiple resources:** The following optional single-nested configuration blocks have been converted from `SingleNestedAttribute` (attribute-assignment style: `block = { ... }`) to `SingleNestedBlock` (HCL block style: `block { ... }`). All existing configurations using the `=` assignment form must be updated to use bare block syntax:
  * `komodo_action`: `schedule`, `webhook`
  * `komodo_alerter`: `endpoint`
  * `komodo_builder`: `url_config`, `server_config`, `aws_config`
  * `komodo_procedure`: `schedule`, `webhook`
  * `komodo_repo`: `source`, `webhook`, `on_clone`, `on_pull`, `environment`
  * `komodo_resource_sync`: `webhook`
  * `komodo_server`: `alerts`
  * `komodo_stack`: `source`, `compose`, `environment`, `build`, `webhook`, `pre_deploy`, `post_deploy`
* **`komodo_build` resource / data source:** Complete schema overhaul:
  * The flat `version` block (`major`, `minor`, `patch` as integer attributes) and the top-level `auto_increment_version` attribute have been replaced by a `version` block with two sub-attributes: `value` (string, e.g. `"1.0.0"`) and `auto_increment_enabled` (bool).
  * Flat source attributes (`git_provider`, `git_https`, `git_account`, `linked_repo`, `repo`, `branch`, `commit`) have been replaced by a `source` block.
  * Flat image attributes (`image_name`, `image_tag`, `include_latest_tag`, `include_version_tags`, `include_commit_tag`) have been replaced by an `image` block.
  * Flat build attributes (`build_path`, `build_args`, `secret_args`, `extra_args`) have been replaced by a `build` block.
  * `image_registry[].account` has been renamed to `account_id`; `image_registry[].domain` has been removed.
* **`komodo_deployment` resource / data source:** `image.version` is no longer a nested block with `major`, `minor`, and `patch` integer attributes. It is now a plain string attribute formatted as `"MAJOR.MINOR.PATCH"` (e.g. `version = "1.0.0"`). Omit or set to `""` for latest.

FEATURES:

* **`komodo_stack` resource:** New attributes: `auto_update_enabled`, `auto_update_scope`, `poll_updates_enabled`, `alerts_enabled`, `extra_arguments`, `compose_cmd_wrapper`, `compose_cmd_wrapper_include`, `ignore_services`, `links`, and `destroy_enforced`.
* **`komodo_repo` resource:** New `links` attribute for quick links in the Komodo UI.
* **`komodo_build` resource:** New `links` attribute for quick links in the Komodo UI.
* **`komodo_deployment` resource:** New `links` attribute for quick links in the Komodo UI.

BUG FIXES:

* **Git account resolution:** `ResolveGitAccountID` now tries an exact `domain + username` match first and falls back to `username`-only matching, fixing resolution failures for custom-hosted git providers.
* **Docker registry account resolution:** New `ResolveDockerRegistryAccountID` client method uses the same two-step matching logic, replacing the previous best-effort approach.
* **`komodo_builder` data source / resource:** `ListBuilders` now calls the `ListFullBuilders` API endpoint to retrieve complete builder configuration data.
* **`komodo_build`, `komodo_deployment` resources:** Removed incorrect text-based "not found" detection from `GetBuild` and `GetDeployment` API response parsing that could suppress real errors.
* **`komodo_server` resource:** The `alerts` block is now only populated when it was already present in the plan, preventing spurious diffs for servers configured without an explicit `alerts` block.
* **`komodo_stack`, `komodo_repo` resources:** `webhook.secret` is now correctly marked as `Sensitive`, preventing the value from appearing in plain text in plan output and logs.
* **`komodo_build` acceptance tests:** Simplified `testAccBuildResourceWithSourceConfig` by removing the redundant `path` parameter (now hardcoded inside the helper), aligning call sites with the updated schema.

---

## 0.7.0 (April 13, 2026)

BREAKING CHANGES:

* **`komodo_procedure` resource / data source:**
  * The `stages` JSON string attribute has been replaced by a `stage` nested list block. Each `stage` block has a `name` attribute and one or more `execution` nested blocks with `type`, `parameters` (map), and `enabled` attributes.
  * `failure_alert` has been renamed to `failure_alert_enabled` for consistency with the naming convention used across other resources.
* **`komodo_builds` data source:** The `repo_id` and `builder_id` filter attributes have been removed. The data source now always returns all builds.
* **`komodo_deployments` data source:** The `server_id` filter attribute has been removed. The data source now always returns all deployments.
* **`komodo_networks` data source:** The previously required `server_id` attribute has been removed. The data source now lists Docker networks across all Komodo-managed servers instead of a single server.
* **`komodo_repos` data source:** The `server_id` and `builder_id` filter attributes have been removed. The data source now always returns all repositories.
* **`komodo_resource_syncs` data source:** The `repo_id` filter attribute has been removed. The data source now always returns all resource syncs.
* **`komodo_stacks` data source:** The `server_id` and `repo_id` filter attributes have been removed. The data source now always returns all stacks.

FEATURES:

* **`komodo_terminal` resource:** Manages a Komodo terminal session attached to a target resource (server, deployment, or stack). Supports `target_type`, `target_id`, `container`, `service`, `mode`, and `command` attributes.
* **`komodo_terminal` data source:** Reads an existing Komodo terminal session by name.
* **`komodo_terminals` data source:** Lists all Komodo terminal sessions visible to the authenticated user.

---

## 0.6.0 (April 12, 2026)

BREAKING CHANGES:

* **`komodo_action` resource / data source:** Several attributes have been restructured:
  * Flat schedule attributes (`schedule_format`, `schedule`, `schedule_enabled`, `schedule_timezone`, `schedule_alert`) have been replaced by a nested `schedule` block with sub-attributes `format`, `expression`, `enabled`, `timezone`, and `alert_enabled`.
  * Flat webhook attributes (`webhook_enabled`, `webhook_secret`) have been replaced by a nested `webhook` block with `enabled` and `secret`.
  * `failure_alert` → `failure_alert_enabled`
  * `run_at_startup` → `run_on_startup_enabled`
  * `reload_deno_deps` → `reload_dependencies_enabled`
  * The `arguments` string attribute and `arguments_format` have been replaced by an `argument` list block with `name` and `value` sub-attributes.
* **`komodo_procedure` resource / data source:** Flat schedule and webhook attributes have been replaced by nested `schedule` and `webhook` blocks (same structure as `komodo_action`).
* **`komodo_build` resource / data source:** Flat webhook attributes (`webhook_enabled`, `webhook_secret`) have been replaced by a nested `webhook` block with `enabled` and `secret`.
* **`komodo_resource_sync` resource / data source:** Flat webhook attributes (`webhook_enabled`, `webhook_secret`) have been replaced by a nested `webhook` block with `enabled` and `secret`.
* **`komodo_builder` resource / data source:** The `builder_type` attribute has been renamed to `type`.
* **`komodo_user` resource:** `create_servers` → `create_server_enabled` and `create_builds` → `create_build_enabled`, for consistency with the naming convention introduced for `komodo_service_user` in 0.4.0.

FEATURES:

* **Tags support across all major resources:** A `tags` attribute (list of tag IDs) has been added to `komodo_action`, `komodo_alerter`, `komodo_build`, `komodo_builder`, `komodo_deployment`, `komodo_procedure`, `komodo_repo`, `komodo_resource_sync`, `komodo_server`, and `komodo_stack`. Use `komodo_tag.<name>.id` to reference tags.

---

## 0.5.0 (April 12, 2026)

FEATURES:

* **In-place rename for most resources:** The following resources no longer force replacement when `name` is changed. Instead, Terraform calls the Komodo `Rename*` API and updates in place: `komodo_action`, `komodo_alerter`, `komodo_build`, `komodo_builder`, `komodo_deployment`, `komodo_procedure`, `komodo_repo`, `komodo_resource_sync`, `komodo_server`, `komodo_stack`.

BREAKING CHANGES:

* **`komodo_alerter` resource / data source:** The endpoint configuration has been redesigned for simplicity:
  * The `endpoint_type` attribute and the five separate endpoint blocks (`custom_endpoint`, `slack_endpoint`, `discord_endpoint`, `ntfy_endpoint`, `pushover_endpoint`) have been replaced by a single `endpoint` block with `type` (required), `url` (required), and `email` (optional) attributes.
  * The `alert_types` attribute has been renamed to `types`.
* **`komodo_tag` resource:** Changing the tag `name` no longer forces replacement. Rename is now handled by updating the tag in place via the `UpdateTag` API.

ENHANCEMENTS:

* **`komodo_alerter` resource:** Added `resource` list block to filter alerts to specific resources (include or exclude individual resources by type and id).
* **`komodo_alerter` resource:** Added `maintenance` list block to configure scheduled maintenance windows during which alerts from the alerter are suppressed. Supports `Daily`, `Weekly`, and `OneTime` schedule types.
* **`komodo_alerter` resource:** Added `ValidateConfig` to enforce that at most one `endpoint` block is present.

DOCUMENTATION:

* **README:** Expanded provider documentation with additional configuration examples and usage guidance.

BUG FIXES:

* **`komodo_user_group` acceptance tests:** Removed unused `testAccUserGroupHasMember` helper.
* **`komodo_repo` acceptance tests:** Simplified `testAccRepoResourceConfig_withConfig` by removing the redundant `domain` parameter (now hardcoded inside the helper), aligning tests with the `0.2.0` schema change that dropped `source.url`.

---

## 0.4.0 (April 12, 2026)

FEATURES:

* **`komodo_api_key` data source:** Reads an existing Komodo API key by key ID or name. Supports looking up keys belonging to service users via `service_user_id`.

BREAKING CHANGES:

* **`komodo_api_key` resource / data source:** The `expires` attribute has been renamed to `expires_at` for consistency with other timestamp fields across the provider. Update all configuration references accordingly.
* **`komodo_api_key` resource / data source:** The `expires_at` attribute (formerly `expires`) now accepts an RFC3339 string (e.g. `"2030-01-01T00:00:00Z"`) instead of a Unix millisecond integer. Use `""` (empty string) for no expiration.
* **`komodo_onboarding_key` resource / data source:** The `expires` and `created_at` attributes now return RFC3339 strings instead of Unix millisecond integers.
* **`komodo_user_group` resource / data sources:** The `updated_at` attribute now returns an RFC3339 string instead of a Unix millisecond integer.

ENHANCEMENTS:

* **`komodo_api_key` resource:** Plan-time validation now rejects `expires_at` values that are not valid RFC3339 timestamps, or that represent a date already in the past.
* **`komodo_user_group_membership` resource:** Creating a membership now fails at apply time with a clear error if the target user group has `everyone_enabled = true`.
* **`komodo_user_group` resource:** Config validation blocks setting `everyone_enabled = true` together with a non-empty `users` list.
* **`komodo_service_user` resource:** The `admin`, `create_servers`, and `create_builds` attributes have been renamed to `admin_enabled`, `create_server_enabled`, and `create_build_enabled` respectively, matching the naming convention used by `komodo_user`. Both `enabled` (default `true`) and `admin_enabled` (default `false`) now have static defaults, eliminating "(known after apply)" noise on first plan.
* **`komodo_service_user` resource:** Config validation blocks setting `admin_enabled = true` together with `create_server_enabled = true` or `create_build_enabled = true`.

---

## 0.3.0 (April 11, 2026)

FEATURES:

* **`komodo_version` data source:** Reads the running Komodo Core API server version string.
* **`komodo_stack_deploy_if_changed` action:** Deploys a stack only when its compose definition has changed since the last deployment.
* **`komodo_stack_run_service` action:** Runs a one-off service in a stack via `docker compose run`.

BREAKING CHANGES:

* **All action resources:** The resource-specific identifier field (e.g. `deployment`, `stack`, `build`, `repo`, `server`, `procedure`, `action`, `alerter`, `sync`) has been renamed to `id` for consistency. Update all action resource configurations accordingly.
* **`komodo_server` resource / data source:** Several fields have been renamed or restructured:
  * `insecure_tls` → `certificate_verification_enabled` (semantics inverted — `true` means TLS verification is **on**)
  * `auto_rotate_keys` → `auto_rotate_keys_enabled`
  * `auto_prune` → `auto_prune_images_enabled`
  * `stats_monitoring` → `historical_system_statistics_enabled`
  * `ignore_mounts` → `ignored_disk_mounts`
  * The individual alert flag attributes (`send_unreachable_alerts`, `send_cpu_alerts`, `send_mem_alerts`, `send_disk_alerts`, `send_version_mismatch_alerts`) and the separate threshold attributes (`cpu_warning`, `cpu_critical`, `mem_warning`, `mem_critical`, `disk_warning`, `disk_critical`) have been replaced by a single nested `alerts` block with `enabled`, `types` (set), and a `thresholds` sub-block.

ENHANCEMENTS:

* **`komodo_server` resource:** Added `public_key` (Computed) attribute that exposes the server's public key.
* **`komodo_server` resource:** Added `maintenance` list block for configuring scheduled maintenance windows (name, schedule type, day/date, hour, minute, duration, timezone, enabled).
* **`komodo_server` resource:** Config validation now rejects plans where `alerts.enabled = true` but `alerts.types` is empty, providing a clear error message.
* **`komodo_onboarding_key` resource:** Added a plan-time version guard — plans fail with a descriptive error when the connected Komodo Core server is older than v2.0.0.
* **`komodo_user` resource:** Improved `admin` attribute description to document that promoting a user to admin requires the provider to be authenticated as a superuser (root/init admin).

---

## 0.2.0 (April 10, 2026)

FEATURES:

* **`komodo_builds` data source:** Added `builder_id` and `repo_id` filter arguments to limit results to builds using a specific builder or sourced from a specific repo.
* **`komodo_deployments` data source:** Added `server_id` filter argument to limit results to deployments running on a specific server.
* **`komodo_repos` data source:** Added `builder_id` and `server_id` filter arguments to limit results to repos built or cloned on specific resources.
* **`komodo_resource_syncs` data source:** Added `repo_id` filter argument to limit results to resource syncs sourced from a specific repo.
* **`komodo_stacks` data source:** Added `repo_id` and `server_id` filter arguments to limit results to stacks sourced from or running on specific resources.

BREAKING CHANGES:

* **`komodo_repo` resource / data source:** The `source.url` attribute has been removed. It is replaced by the separate `source.domain` (e.g. `github.com`) and `source.https_enabled` attributes. When `source.account_id` is set, `domain` and `https_enabled` are derived automatically and must not be specified.
* **`komodo_stack` resource / data source:** The `compose.files` block has been renamed to `compose` and its `paths` attribute has been renamed to `file_paths`. Update all configurations and state references accordingly.

ENHANCEMENTS:

* **`komodo_repo` resource:** `source.branch` now defaults to `main` when not specified.
* **Documentation:** All resource, data source, and action pages are now grouped by domain (Stacks, Repos, Builds, Deployments, Procedures, Actions, Servers, Networks, Alerters, Resource Syncs, Users & Access, Configuration) on the Terraform Registry sidebar via the `subcategory` frontmatter field.

BUG FIXES:

* **`komodo_repo` resource:** Fixed "Provider produced inconsistent result" error when `source.account_id` is set — `domain` and `https_enabled` are now correctly stored as null in state when derived from the account.
* **`komodo_repo` resource:** Fixed `source.https_enabled` incorrectly showing as "(known after apply)" due to a stray `Computed: true` in the schema.

---

## 0.1.1 (April 10, 2026)

BUG FIXES:

* **`komodo_stack` resource:** Fixed trailing newline inconsistency in `pre_deploy` and `post_deploy` fields causing unnecessary diffs on plan.

---

## 0.1.0 (April 10, 2026)

FEATURES:

* **New Resource:** `komodo_action`
* **New Resource:** `komodo_alerter`
* **New Resource:** `komodo_api_key`
* **New Resource:** `komodo_build`
* **New Resource:** `komodo_builder`
* **New Resource:** `komodo_deployment`
* **New Resource:** `komodo_network`
* **New Resource:** `komodo_onboarding_key`
* **New Resource:** `komodo_procedure`
* **New Resource:** `komodo_provider_account`
* **New Resource:** `komodo_registry_account`
* **New Resource:** `komodo_repo`
* **New Resource:** `komodo_resource_sync`
* **New Resource:** `komodo_server`
* **New Resource:** `komodo_service_user`
* **New Resource:** `komodo_stack`
* **New Resource:** `komodo_tag`
* **New Resource:** `komodo_user`
* **New Resource:** `komodo_user_group`
* **New Resource:** `komodo_user_group_membership`
* **New Resource:** `komodo_variable`
* **New Data Source:** `komodo_action`
* **New Data Source:** `komodo_actions`
* **New Data Source:** `komodo_alerter`
* **New Data Source:** `komodo_alerters`
* **New Data Source:** `komodo_build`
* **New Data Source:** `komodo_builds`
* **New Data Source:** `komodo_builder`
* **New Data Source:** `komodo_builders`
* **New Data Source:** `komodo_deployment`
* **New Data Source:** `komodo_deployments`
* **New Data Source:** `komodo_network`
* **New Data Source:** `komodo_networks`
* **New Data Source:** `komodo_onboarding_key`
* **New Data Source:** `komodo_procedure`
* **New Data Source:** `komodo_procedures`
* **New Data Source:** `komodo_provider_account`
* **New Data Source:** `komodo_provider_accounts`
* **New Data Source:** `komodo_registry_account`
* **New Data Source:** `komodo_registry_accounts`
* **New Data Source:** `komodo_repo`
* **New Data Source:** `komodo_repos`
* **New Data Source:** `komodo_resource_sync`
* **New Data Source:** `komodo_resource_syncs`
* **New Data Source:** `komodo_server`
* **New Data Source:** `komodo_servers`
* **New Data Source:** `komodo_service_user`
* **New Data Source:** `komodo_service_users`
* **New Data Source:** `komodo_stack`
* **New Data Source:** `komodo_stacks`
* **New Data Source:** `komodo_tag`
* **New Data Source:** `komodo_tags`
* **New Data Source:** `komodo_user`
* **New Data Source:** `komodo_users`
* **New Data Source:** `komodo_user_group`
* **New Data Source:** `komodo_user_groups`
* **New Data Source:** `komodo_variable`
* **New Data Source:** `komodo_variables`
