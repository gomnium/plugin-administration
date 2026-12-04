<template>
  <span class="gm-running-dot" aria-hidden="true"></span>
</template>
<style scoped>
.gm-running-dot { display:inline-block; width:.45rem; height:.45rem; border-radius:50%; margin-inline-end:.4rem; background:currentColor; }
@media (prefers-reduced-motion: no-preference) {
  .gm-running-dot { animation:gm-pulse 2s ease-in-out infinite alternate; }
  @keyframes gm-pulse { to { opacity:.45; } }
}
</style>
