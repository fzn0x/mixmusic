- Music folders on a network drive, which can't be watched for changes,
  are read again every 15 minutes while the network is there, reading only
  what changed, so new files show without a rescan. Rescan network folders,
  under the folders once one is on a network drive, sets every 5, 15 or 60
  minutes, or Off. A folder on a network drive that wasn't there as
  MixMusic started, as when its server was off, is read within 30 seconds
  of its return (#925).
