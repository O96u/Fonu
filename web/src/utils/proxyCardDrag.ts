// Native card drag behavior shared by both proxy views.
export function isCardDragControl(event:PointerEvent):boolean {
  return event.button!==0||(event.target instanceof Element&&!!event.target.closest('button,a,input,textarea,select,[role="switch"],[role="button"],[contenteditable="true"],.proxy-entry-card__body'))
}
export function setCardDragImage(event:DragEvent,card:HTMLElement) {
  const rect=card.getBoundingClientRect()
  const x=Math.max(0,Math.min(card.offsetWidth,event.clientX-rect.left))
  const y=Math.max(0,Math.min(card.offsetHeight,event.clientY-rect.top))
  event.dataTransfer?.setDragImage(card,x,y)
}
