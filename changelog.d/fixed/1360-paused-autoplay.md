- A paused track whose audio expires or fails to load stays paused rather
  than skipping to the next track and playing on its own. If a paused
  track ends, it still counts toward the sleep timer and leaves the next
  track (or itself on repeat one) paused at its start, or stops at the end
  of the queue (#1360).
