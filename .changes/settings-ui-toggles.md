### Added
- Dashboard toggles for the v1.7.0 settings that previously had no UI:
  Reversible Compaction (Token Saver, section 9), and Context-Window
  Fallback, Quota Wait (+ max seconds, 0 = 60), Weighted Credential
  Scheduling, and Statusline Endpoint (Profile settings, Default Routing
  Strategy card). Indonesian translations added for the new labels.
- `quotaWaitMaxSeconds` parser now accepts 0 so the value can be reset to
  the 60-second default from the UI (previously 0 was ignored).
