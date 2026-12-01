export const statuses = { open: '待认领', in_progress: '处理中', resolved: '已解决', closed: '已关闭' }
export const priorities = { normal: '普通', high: '高优先级' }
export const categories = { general: '一般咨询', account: '账户问题', billing: '账单支付', technical: '技术支持' }
export const roles = { user: '普通用户', agent: '客服', admin: '管理员' }
const formatter = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
})
export function dateTime(value) {
  return value ? formatter.format(new Date(value)) : '—'
}
