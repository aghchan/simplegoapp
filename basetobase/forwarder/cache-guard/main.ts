const mode = process.env.ACTIONS_CACHE_MODE;
console.log(`cache mode: ${mode ?? "(unset)"}`);
if (mode !== "none") {
  console.log("::error::ACTIONS_CACHE_MODE must be exactly none: this job runs PR code and must not read or write the Actions cache");
  process.exitCode = 1;
}
