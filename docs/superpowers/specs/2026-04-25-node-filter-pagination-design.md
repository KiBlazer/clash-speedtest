# Node Filter Pagination Design

## Purpose

Large Clash groups can contain dozens of nodes, so interactive mode needs a node review step before testing. Users should be able to page through group nodes, filter by keyword, and test only the filtered set.

## Behavior

- After selecting a group, show the group's node list before confirmation.
- Display 10 nodes per page.
- Commands:
  - `n`: next page.
  - `p`: previous page.
  - `/keyword`: filter nodes by keyword.
  - `c`: clear filter.
  - empty input: test the current filtered list.
  - `q`: go back/cancel from the selected group flow.
- Filtering is case-insensitive for ASCII and works by substring matching for Chinese text.
- The filtered set, not only the visible page, is used for testing.
- If no nodes match the keyword, keep the previous list and show a clear message.

## Command-Line Mode

Add:

```bash
clash-speedtest group AnyTLS --include 新加坡
```

`--include` filters group nodes before testing. If no nodes match, the command exits without switching nodes.

## Acceptance Criteria

- Interactive mode can page through large groups.
- Interactive mode can filter `AnyTLS` to nodes containing `新加坡`.
- Group tests run only against filtered nodes.
- Existing group behavior without `--include` still tests all nodes.
