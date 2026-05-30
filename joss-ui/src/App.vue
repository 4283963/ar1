<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'

const API_URL = '/api/humidity/latest'
const FAN_STATUS_URL = '/api/fan/status'
const FAN_ON_URL = '/api/fan/on'
const HUMIDITY_THRESHOLD = 70.0
const WARNING_THRESHOLD = 65.0

const readings = ref([])
const lastUpdate = ref(null)
const loading = ref(true)
const error = ref(null)
const fanStatus = ref({})
const turningFanOn = ref({})
let pollingTimer = null
let fanPollingTimer = null

const levelNames = {
  low: '低层',
  mid: '中层',
  high: '高层'
}

const levelIcons = {
  low: '⬇️',
  mid: '➡️',
  high: '⬆️'
}

const shelves = computed(() => {
  const shelfMap = {}
  
  if (!Array.isArray(readings.value)) {
    return []
  }
  
  readings.value.forEach(r => {
    if (!r || !r.shelfId || !r.level) {
      return
    }
    
    const humidity = typeof r.humidity === 'number' ? r.humidity : 0
    const shelfId = String(r.shelfId)
    const shelfName = r.shelfName || shelfId
    const level = String(r.level)
    const timestamp = r.timestamp || Date.now()
    
    if (!shelfMap[shelfId]) {
      shelfMap[shelfId] = {
        id: shelfId,
        name: shelfName,
        levels: [],
        status: 'normal',
        fanOn: false,
        manualMode: false
      }
    }
    shelfMap[shelfId].levels.push({
      level: level,
      humidity: humidity,
      timestamp: timestamp,
      status: getStatus(humidity)
    })
  })

  return Object.values(shelfMap).map(shelf => {
    shelf.levels.sort((a, b) => {
      const order = { low: 0, mid: 1, high: 2 }
      const orderA = order[a.level] ?? 99
      const orderB = order[b.level] ?? 99
      return orderA - orderB
    })
    
    const fan = fanStatus.value[shelf.id]
    if (fan) {
      shelf.fanOn = fan.fanOn
      shelf.manualMode = fan.manualMode
    }
    
    const hasDanger = shelf.levels.some(l => l.status === 'danger')
    const hasWarning = shelf.levels.some(l => l.status === 'warning')
    
    if (hasDanger) {
      shelf.status = 'danger'
    } else if (hasWarning) {
      shelf.status = 'warning'
    } else {
      shelf.status = 'normal'
    }
    
    return shelf
  })
})

const hasDanger = computed(() => {
  return shelves.value.some(s => s.status === 'danger')
})

const dangerCount = computed(() => {
  let count = 0
  shelves.value.forEach(s => {
    s.levels.forEach(l => {
      if (l.status === 'danger') count++
    })
  })
  return count
})

const sensorCount = computed(() => {
  return readings.value.length
})

function getStatus(humidity) {
  const h = Number(humidity) || 0
  if (h >= HUMIDITY_THRESHOLD) return 'danger'
  if (h >= WARNING_THRESHOLD) return 'warning'
  return 'normal'
}

function formatHumidity(humidity) {
  const h = Number(humidity)
  if (isNaN(h)) {
    return '0.0'
  }
  return h.toFixed(1)
}

function getStatusText(status) {
  const texts = {
    normal: '正常',
    warning: '偏高',
    danger: '异常'
  }
  return texts[status]
}

function formatTime(timestamp) {
  if (!timestamp) {
    return '--:--:--'
  }
  const date = new Date(timestamp)
  if (isNaN(date.getTime())) {
    return '--:--:--'
  }
  return date.toLocaleTimeString('zh-CN', { 
    hour: '2-digit', 
    minute: '2-digit', 
    second: '2-digit' 
  })
}

async function fetchData() {
  try {
    const response = await fetch(API_URL)
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`)
    const data = await response.json()
    
    if (Array.isArray(data)) {
      readings.value = data
      error.value = null
    } else {
      readings.value = []
    }
    lastUpdate.value = new Date()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function fetchFanStatus() {
  try {
    const response = await fetch(FAN_STATUS_URL)
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`)
    const data = await response.json()
    if (Array.isArray(data)) {
      const statusMap = {}
      data.forEach(item => {
        statusMap[item.shelfId] = item
      })
      fanStatus.value = statusMap
    }
  } catch (e) {
    console.error('Failed to fetch fan status:', e)
  }
}

async function turnOnFan(shelfId) {
  if (turningFanOn.value[shelfId]) return
  turningFanOn.value[shelfId] = true
  try {
    const response = await fetch(FAN_ON_URL, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ shelfId: shelfId })
    })
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`)
    const result = await response.json()
    if (result.status === 'ok') {
      alert(`✅ ${result.message}`)
    }
    await fetchFanStatus()
  } catch (e) {
    alert('❌ 开启排风扇失败，请稍后重试')
  } finally {
    turningFanOn.value[shelfId] = false
  }
}

function startPolling() {
  fetchData()
  fetchFanStatus()
  pollingTimer = setInterval(fetchData, 2000)
  fanPollingTimer = setInterval(fetchFanStatus, 2000)
}

function stopPolling() {
  if (pollingTimer) {
    clearInterval(pollingTimer)
    pollingTimer = null
  }
  if (fanPollingTimer) {
    clearInterval(fanPollingTimer)
    fanPollingTimer = null
  }
}

onMounted(() => {
  startPolling()
})

onUnmounted(() => {
  stopPolling()
})
</script>

<template>
  <div class="app">
    <div v-if="hasDanger" class="alert-banner">
      ⚠️ 警告：检测到 {{ dangerCount }} 处湿度异常！请立即检查！
    </div>

    <div class="header">
      <h1>🍃 制香作坊湿度监控系统</h1>
      <p class="subtitle">实时监控晾香房各货架湿度状态</p>
    </div>

    <div class="status-bar">
      <div class="status-item">
        <div class="status-indicator" :class="{ danger: hasDanger }"></div>
        <span>系统状态: {{ hasDanger ? '异常' : '正常运行' }}</span>
      </div>
      <div class="status-item">
        <span>在线传感器: {{ sensorCount }} 个</span>
      </div>
      <div class="status-item">
        <span>异常点位: {{ dangerCount }} 个</span>
      </div>
      <div class="status-item">
        <span>运行中排风扇: {{ Object.values(fanStatus).filter(f => f.fanOn).length }} 台</span>
      </div>
    </div>

    <div v-if="loading && readings.length === 0" class="empty-state">
      <div class="icon">⏳</div>
      <p>正在加载传感器数据...</p>
    </div>

    <div v-else-if="readings.length === 0" class="empty-state">
      <div class="icon">📡</div>
      <p>暂无传感器数据</p>
      <p style="font-size: 0.9rem; margin-top: 10px; color: #666;">
        请确保 joss-agent 和 joss-core 服务已启动
      </p>
    </div>

    <div v-else class="shelf-grid">
      <div 
        v-for="shelf in shelves" 
        :key="shelf.id" 
        class="shelf-card"
        :class="shelf.status"
      >
        <div class="shelf-header">
          <h2>{{ shelf.name }}</h2>
          <span class="shelf-status" :class="shelf.status">
            {{ getStatusText(shelf.status) }}
          </span>
        </div>

        <div v-if="shelf.fanOn" class="fan-running-banner">
          <span class="fan-spin">🌀</span>
          <span>排风扇运行中，加速降湿...</span>
        </div>

        <div class="fan-control-section">
          <button 
            v-if="!shelf.fanOn"
            class="fan-button"
            :class="{ disabled: turningFanOn[shelf.id] }"
            @click="turnOnFan(shelf.id)"
          >
            <span class="fan-icon">🔌</span>
            <span>一键开启排风扇强制阴干</span>
          </button>
          <div v-else class="fan-running-info">
            <span class="fan-icon-active">🌀</span>
            <span>手动抽风模式</span>
          </div>
        </div>
        
        <div class="level-list">
          <div 
            v-for="level in shelf.levels" 
            :key="level.level"
            class="level-item"
            :class="level.status"
          >
            <div class="level-info">
              <div class="level-icon">{{ levelIcons[level.level] }}</div>
              <div class="level-name">{{ levelNames[level.level] }}</div>
            </div>
            <div class="level-humidity">
              <div class="humidity-value" :class="level.status">
                {{ formatHumidity(level.humidity) }}%
              </div>
              <div class="humidity-label">{{ formatTime(level.timestamp) }}</div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="lastUpdate" class="last-update">
      最后更新时间: {{ lastUpdate.toLocaleString('zh-CN') }}
    </div>
  </div>
</template>
