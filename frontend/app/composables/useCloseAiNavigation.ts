export interface CloseAiNavLink {
  label: string
  desc: string
  icon: string
  to: string
  group: string
}

export function useCloseAiNavigation() {
  const { text } = useLibraryLocale()

  const menus = computed(() => [
    {
      label: text('概览工作台', 'Overview'),
      shortLabel: text('概览', 'Home'),
      icon: 'i-lucide-layout-dashboard',
      to: '/'
    },
    {
      label: text('模型供给', 'Model Supply'),
      shortLabel: text('供给', 'Supply'),
      icon: 'i-lucide-cpu',
      children: [
        {
          label: text('上游 Provider', 'Providers'),
          icon: 'i-lucide-server',
          to: '/providers'
        },
        {
          label: text('模型目录', 'Model Catalog'),
          icon: 'i-lucide-boxes',
          to: '/models'
        },
        {
          label: text('模型包治理', 'Model Packages'),
          icon: 'i-lucide-package',
          to: '/packages'
        }
      ]
    },
    {
      label: text('组织与授权', 'Governance'),
      shortLabel: text('授权', 'Access'),
      icon: 'i-lucide-shield-check',
      children: [
        {
          label: text('团队管理', 'Teams'),
          icon: 'i-lucide-users',
          to: '/teams'
        },
        {
          label: text('人员台账', 'Users'),
          icon: 'i-lucide-user-round',
          to: '/users'
        },
        {
          label: text('Virtual Key', 'Virtual Keys'),
          icon: 'i-lucide-key-round',
          to: '/keys'
        }
      ]
    },
    {
      label: text('观测与审计', 'Observability'),
      shortLabel: text('观测', 'Observe'),
      icon: 'i-lucide-activity',
      children: [
        {
          label: text('用量监控', 'Usage Analytics'),
          icon: 'i-lucide-chart-spline',
          to: '/usage'
        },
        {
          label: text('审计日志', 'Audit Logs'),
          icon: 'i-lucide-scroll-text',
          to: '/logs'
        }
      ]
    },
    {
      label: text('网关运维', 'Gateway Ops'),
      shortLabel: text('运维', 'Ops'),
      icon: 'i-lucide-network',
      children: [
        {
          label: text('Bifrost 节点', 'Gateway Nodes'),
          icon: 'i-lucide-server-cog',
          to: '/nodes'
        },
        {
          label: text('同步任务队列', 'Sync Queue'),
          icon: 'i-lucide-list-checks',
          to: '/sync-tasks'
        }
      ]
    },
    {
      label: text('系统设置', 'Settings'),
      shortLabel: text('设置', 'Prefs'),
      icon: 'i-lucide-sliders-horizontal',
      to: '/settings'
    }
  ])

  const allLinks = computed<CloseAiNavLink[]>(() => [
    {
      label: text('概览工作台', 'Overview & Workbench'),
      desc: text('实时 Token 拆解、缓存命中率与集群态势', 'Token split, cache hit rate & cluster health'),
      icon: 'i-lucide-layout-dashboard',
      to: '/',
      group: text('总览', 'Overview')
    },
    {
      label: text('上游 Provider', 'Upstream Providers'),
      desc: text('管理 OpenAI / Anthropic / 自定义兼容端点', 'Configure OpenAI, Anthropic & custom endpoints'),
      icon: 'i-lucide-server',
      to: '/providers',
      group: text('模型供给', 'Model Supply')
    },
    {
      label: text('模型目录', 'Model Catalog'),
      desc: text('上下文窗口、三分项定价与上下线控制', 'Context windows, pricing & active switches'),
      icon: 'i-lucide-boxes',
      to: '/models',
      group: text('模型供给', 'Model Supply')
    },
    {
      label: text('模型包治理', 'Model Packages'),
      desc: text('打包模型、实时变更影响预览与并集保护', 'Bundle models with live impact preview'),
      icon: 'i-lucide-package',
      to: '/packages',
      group: text('模型供给', 'Model Supply')
    },
    {
      label: text('团队管理', 'Teams & Quotas'),
      desc: text('分配模型包、预算周期与 TPM/RPM 限流', 'Assign packages, budgets & TPM/RPM limits'),
      icon: 'i-lucide-users',
      to: '/teams',
      group: text('组织与授权', 'Governance')
    },
    {
      label: text('人员台账', 'Users Directory'),
      desc: text('研发人员与默认团队归属管理', 'Manage members & default team assignments'),
      icon: 'i-lucide-user-round',
      to: '/users',
      group: text('组织与授权', 'Governance')
    },
    {
      label: text('Virtual Key', 'Virtual Keys'),
      desc: text('团队继承 ∪ 个人额外模型并集与密钥轮换', 'Inherited ∪ extra union governance & key rotation'),
      icon: 'i-lucide-key-round',
      to: '/keys',
      group: text('组织与授权', 'Governance')
    },
    {
      label: text('用量监控', 'Usage Analytics'),
      desc: text('分时输入/缓存/输出拆解、RPM 与 429 分析', 'Time-series token breakdown, RPM & 429 telemetry'),
      icon: 'i-lucide-chart-spline',
      to: '/usage',
      group: text('观测与审计', 'Observability')
    },
    {
      label: text('审计日志', 'Audit Logs'),
      desc: text('轻量元数据检索、长上下文按需详情与脱敏导出', 'Metadata list, collapsible detail & redacted export'),
      icon: 'i-lucide-scroll-text',
      to: '/logs',
      group: text('观测与审计', 'Observability')
    },
    {
      label: text('Bifrost 节点', 'Gateway Nodes'),
      desc: text('1..N 节点健康探测与配置漂移全量对账', 'Multi-node health probes & drift reconciliation'),
      icon: 'i-lucide-server-cog',
      to: '/nodes',
      group: text('网关运维', 'Gateway Ops')
    },
    {
      label: text('同步任务队列', 'Sync Queue'),
      desc: text('指数退避重试队列与失败任务手动调度', 'Exponential backoff retry queue & manual retry'),
      icon: 'i-lucide-list-checks',
      to: '/sync-tasks',
      group: text('网关运维', 'Gateway Ops')
    },
    {
      label: text('系统设置', 'System Settings'),
      desc: text('外观主题、多布局偏好与 SDK 接入指南', 'Theme, layout modes & SDK endpoint reference'),
      icon: 'i-lucide-sliders-horizontal',
      to: '/settings',
      group: text('系统', 'System')
    }
  ])

  return { menus, allLinks }
}
