<template>
  <div class="mt-2">
    <div class="flex flex-col md:flex-row gap-4">
      <div class="w-full">
        <el-card class="min-w-96">
          <template #header>
            <el-divider>{{ $GIN_VUE_ADMIN.appName }} 项目信息</el-divider>
          </template>
          <div>
            <div class="w-full flex items-center justify-center">
              <img
                class="org-img dom-center"
                src="@/assets/logo.png"
                :alt="$GIN_VUE_ADMIN.appName"
              />
            </div>
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 mt-4">
              <div
                v-for="item in projectItems"
                :key="item.label"
                class="rounded border border-gray-100 p-4 text-center"
              >
                <div class="text-sm text-gray-500">{{ item.label }}</div>
                <div class="mt-2 text-lg font-semibold">{{ item.value }}</div>
              </div>
            </div>
          </div>
        </el-card>
      </div>
    </div>
  </div>
</template>

<script setup>
  defineOptions({
    name: 'About'
  })

  const projectItems = [
    { label: '前端', value: 'Vue 3' },
    { label: '后端', value: 'Gin' },
    { label: '权限', value: 'Casbin' }
  ]
</script>

<style scoped>
  .avatar-img {
    float: left;
    height: 40px;
    width: 40px;
    border-radius: 50%;
    -webkit-border-radius: 50%;
    -moz-border-radius: 50%;
    margin-top: 15px;
  }

  .org-img {
    height: 150px;
    width: 150px;
  }

  .dom-center {
    margin-left: 50%;
    transform: translateX(-50%);
  }
</style>
