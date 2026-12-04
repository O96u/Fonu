import wecom from '../assets/brand/notify/wecom.svg'
import dingtalk from '../assets/brand/notify/dingtalk.svg'
import feishu from '../assets/brand/notify/feishu.svg'
import telegram from '../assets/brand/notify/telegram.svg'
import bark from '../assets/brand/notify/bark.png'
import ntfy from '../assets/brand/notify/ntfy.svg'
import gotify from '../assets/brand/notify/gotify.png'
import {MailOutline,LinkOutline,NotificationsOutline} from '@vicons/ionicons5'

export const notifyChannels=[
 {key:'wecom',label:'企业微信',image:wecom},
 {key:'dingtalk',label:'钉钉',image:dingtalk},
 {key:'feishu',label:'飞书',image:feishu},
 {key:'telegram',label:'Telegram',image:telegram},
 {key:'bark',label:'Bark',image:bark},
 {key:'ntfy',label:'ntfy',image:ntfy},
 {key:'gotify',label:'Gotify',image:gotify},
 {key:'email',label:'邮件 SMTP',icon:MailOutline},
 {key:'custom',label:'自定义 Webhook',icon:LinkOutline},
] as const
export type ChannelKey=typeof notifyChannels[number]['key']
export function getNotifyChannel(key:string){
 const base=key==='wecom_app'?'wecom':key==='feishu_app'?'feishu':key==='webhook'?'custom':key
 const item=notifyChannels.find(channel=>channel.key===base)
 return {image:item&&'image' in item?item.image:undefined,icon:item&&'icon' in item?item.icon:NotificationsOutline,label:key==='wecom_app'?'企业微信应用':key==='feishu_app'?'飞书应用':key==='wecom'?'企业微信群机器人':key==='feishu'?'飞书群机器人':key==='webhook'?'Webhook':item?.label||key||'未选择通道'}
}
