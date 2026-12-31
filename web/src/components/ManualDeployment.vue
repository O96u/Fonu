<template>
  <n-alert data-testid="fnstore-manual-download" type="info" :bordered="false">
    飞牛商店版仅支持手动部署。请在证书列表下载证书包，并在目标设备上安装。每次续签后需要重新下载并替换文件。
  </n-alert>
</template>

<script setup lang="ts">
import { NAlert } from 'naive-ui'
</script>
