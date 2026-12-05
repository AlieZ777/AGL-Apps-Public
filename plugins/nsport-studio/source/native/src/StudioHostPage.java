// SPDX-License-Identifier: GPL-3.0-only
package bench.hmidemo;

import de.vw.mib.graphics.*;
import de.vw.mib.graphics.drawable.DrawableException;
import de.vw.mib.graphics.drawable.shape.RectangleDrawable;
import de.vw.mib.graphics.font.FontAttribs;
import de.vw.mib.widgets.*;
import de.vw.mib.widgets.controller.DefaultPushButtonController;
import de.vw.mib.widgets.controller.DefaultViewController;
import de.vw.mib.widgets.event.OutEventAdapter;
import de.vw.mib.widgets.models.*;
import de.vw.mib.widgets.params.*;
import de.vw.mib.widgets.ui.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** Host-owned page component. No attach, CIO, desktop traversal or OEM resource mutation.
 * Host must mount only within its own content area, on its UI queue, and call close on exit.
 */
public final class StudioHostPage implements AutoCloseable {
 public interface Host {void post(Runnable action);void back();}
 public static boolean handles(String pluginId){return "nsport-studio".equals(pluginId);}
 private static final String[] ENGINES={"V6 RACE PRO","V6 DEEP","V6 BALANCED","V6 CRISP","N-IGNITION"};
 private static final String[] MODE_NAMES={"COMFORT","SPORT","RACE"};
 private static final String[] MODE_TEXT={"舒适 / 轻回火","运动 / 智能回火","赛道 / 强回火"};
 private static final String[] MODE_THEME={"平顺巡航 · 轻声陪伴","积极升挡 · 情绪拉满","延迟升挡 · 连续降挡"};
 private static final Color4b WHITE=new Color4b(239,245,244), MUTED=new Color4b(155,170,171), MINT=new Color4b(91,232,132),
  DARK=new Color4b(15,19,22), PANEL=new Color4b(29,36,39), PANEL2=new Color4b(36,43,47), RED=new Color4b(100,50,54),
  REDTEXT=new Color4b(255,229,230), BLACKGREEN=new Color4b(16,40,39);
 private final Host host;private final int width,height;
 private final View view=new View();private final Scene scene=new Scene();
 private final ArrayList<WidgetModel> children=new ArrayList<WidgetModel>();private final ArrayList<int[]> boxes=new ArrayList<int[]>();
 private final PanelState model=new PanelState();private final StudioClient client=new StudioClient();
 private final ScheduledExecutorService worker=Executors.newSingleThreadScheduledExecutor(new java.util.concurrent.ThreadFactory(){public Thread newThread(Runnable r){Thread t=new Thread(r,"N-SPORT host page");t.setDaemon(true);return t;}});
 private final AtomicBoolean pending=new AtomicBoolean();private volatile boolean active,closed;private boolean busy;private int seq;
 private StudioClient.Snapshot snapshot;private long sampled;
 private String note="";
 private TextArea engine,modeDesc,rpmInfo,request,health,notice,save,startButton,homeGain,boost,
  moreLabel,enginePick,durationPick,gainReadout,buttonCaption,gearLabel,homeEnginePick,homeTimePick;
 private final ArrayList<WidgetModel> main=new ArrayList<WidgetModel>(), more=new ArrayList<WidgetModel>(), engineOptions=new ArrayList<WidgetModel>(),
  timeOptions=new ArrayList<WidgetModel>(), modeOptions=new ArrayList<WidgetModel>();
 private int section=0, buildSection=-1, returnSection=1;
 public StudioHostPage(Host host,int width,int height){this(host,width,height,null);} 
 StudioHostPage(Host host,int width,int height,StageViewport viewport){
  this.host=host;this.width=width;this.height=height;
  if(host==null)throw new NullPointerException("host");
  if(width<1100||height<540||width>2000||height>1200)throw new IllegalArgumentException("Unsupported host content size");
  ViewParams p=new ViewParams();p.x=0;p.y=0;p.width=width;p.height=height;p.layoutable=false;p.colorBackground=WidgetParams.DEFAULT_COLOR_BLACK_TRANSPARENT;p.backgroundType=0;
  if(viewport!=null)viewport.applyTo(p);
  view.init(p,"NSport.HostPage",0x5e7d0000);view.setUI(scene);view.setController(viewport==null?new DefaultViewController():viewport.newController(this::swipe,this::isSlider,this::slide));

  label("N-SPORT",96,27,380,57,40,WHITE);label("SOUND STUDIO",98,77,340,26,18,MUTED);
  health=label("连接中",1050,37,120,46,27,WHITE);button("返回",1185,30,145,62,1,new Runnable(){public void run(){close();host.back();}});

  buildSection=0;
  // Restore the compact 1.0.0 proportions. Keep the 1.0.3 one-touch action.
  box(24,112,418,451,0);box(460,112,881,451,0);
  engine=label("--",54,145,365,65,43,WHITE);
  modeDesc=label("--",56,211,355,42,25,MINT);
  request=label("连接中",56,396,354,44,26,WHITE);
  box(54,462,358,82,5);
  startButton=label("启动",54,467,358,43,34,WHITE);startButton.set_alignmentHorizontal(1);
  buttonCaption=label("ENGINE START",54,510,358,26,18,MUTED);buttonCaption.set_alignmentHorizontal(1);
  hit(54,462,358,82,()->toggle());
  label("发动机音色",490,142,200,60,28,WHITE);homeEnginePick=button("--",695,142,616,60,1,()->openOptions(2));
  label("驾驶风格",490,222,200,62,28,WHITE);
  for(int i=0;i<3;i++){final int k=i;TextArea v=button(MODE_NAMES[i],695+i*207,222,194,62,10+i,()->edit("style",k));v.set_alignmentHorizontal(1);}
  label("声浪音量",490,302,200,60,28,WHITE);homeGain=label("--",1210,302,110,60,31,WHITE);
  for(int i=0;i<20;i++){final int n=i;hit(695+i*25,302,25,60,()->edit("gain",1+(int)Math.round(n*69.0/19)));}
  label("播放时长",490,382,200,60,28,WHITE);homeTimePick=button("--",695,382,616,60,1,()->openOptions(3));
  label("虚拟转速",490,474,200,44,24,MUTED);rpmInfo=label("--",695,469,190,54,35,WHITE);
  label("RPM",890,479,90,38,20,MUTED);gearLabel=label("G --",1090,469,220,54,29,WHITE);
  moreLabel=button("更多设置",1052,584,289,60,1,()->showSection(1));
  label("驻车操作；确认原厂提示音正常。",30,597,750,30,18,MUTED);

  buildSection=1;
  box(24,112,1317,490,0);label("更多设置",56,132,420,48,36,WHITE);label("上滑或返回可回到主页",1020,138,280,30,18,MUTED);
  label("驾驶模式",56,200,260,34,24,WHITE);
  button("COMFORT",56,242,400,88,40,new Runnable(){public void run(){showSection(4);}});
  button("SPORT",482,242,400,88,41,new Runnable(){public void run(){showSection(4);}});
  button("RACE",908,242,400,88,42,new Runnable(){public void run(){showSection(4);}});
  label("发动机音色",56,365,190,34,24,WHITE);enginePick=button("--",270,356,448,58,1,new Runnable(){public void run(){openOptions(2);}});
  label("播放时长",740,365,190,34,24,WHITE);durationPick=button("--",938,356,370,58,1,new Runnable(){public void run(){openOptions(3);}});
  label("声浪音量",56,440,190,34,24,WHITE);label("1%",273,441,40,28,18,MUTED);gainReadout=label("--",1190,435,100,40,24,WHITE);
  for(int i=0;i<20;i++){final int n=i;hit(330+i*44,434,44,44,new Runnable(){public void run(){edit("gain",1+(int)Math.round(n*69.0/19));}});} 
  label("智能增益修正",56,505,220,34,24,WHITE);button("-",330,496,62,54,1,new Runnable(){public void run(){stepBoost(-5);}});boost=label("0%",412,496,140,54,31,WHITE);button("+",568,496,62,54,2,new Runnable(){public void run(){stepBoost(5);}});
  button("停车试听 30秒",708,496,210,54,2,new Runnable(){public void run(){arm(true);}});save=button("保存设置",936,496,180,54,2,new Runnable(){public void run(){save();}});button("重新读取",1130,496,178,54,1,new Runnable(){public void run(){if(!busy){model.loaded=false;note="重新读取中";render();}}});
  button("返回主页",1045,610,265,56,1,new Runnable(){public void run(){showSection(0);}});

  buildSection=2;
  box(24,112,1317,490,0);label("发动机音色",56,130,1000,58,36,WHITE);label("选择当前声浪音色",58,178,350,28,20,MUTED);
  for(int i=0;i<5;i++){final int k=i;button(ENGINES[i],56+(i%2)*638,240+(i/2)*103,612,82,20+i,new Runnable(){public void run(){showSection(returnSection);edit("preset",k);}});} 
  button("返回",24,610,1317,56,1,new Runnable(){public void run(){showSection(returnSection);}});

  buildSection=3;
  box(24,112,1317,490,0);label("播放时长",56,130,1000,58,36,WHITE);label("实时声浪保持时长",58,178,350,28,20,MUTED);
  String[] times={"90秒","3分钟","5分钟","10分钟","直到手动关闭"};
  for(int i=0;i<5;i++){final int k=i;button(times[i],56+(i%2)*638,240+(i/2)*103,612,82,30+i,new Runnable(){public void run(){showSection(returnSection);edit("duration",PanelState.TIMES[k]);}});} 
  button("返回",24,610,1317,56,1,new Runnable(){public void run(){showSection(returnSection);}});

  buildSection=4;
  box(24,112,1317,490,0);label("驾驶模式",56,130,1000,58,36,WHITE);label("根据不同主题匹配升挡、回火和状态风格",58,178,620,28,20,MUTED);
  button("COMFORT",56,238,408,220,40,new Runnable(){public void run(){showSection(1);edit("style",0);}});
  label("城市巡航 / 平顺安静",88,318,300,28,22,WHITE);label("轻回火  平顺响应",88,355,250,52,19,MUTED);
  button("SPORT",478,238,408,220,41,new Runnable(){public void run(){showSection(1);edit("style",1);}});
  label("运动热血 / 情绪拉满",510,318,300,28,22,WHITE);label("智能升挡  均衡回火",510,355,270,52,19,MUTED);
  button("RACE",900,238,408,220,42,new Runnable(){public void run(){showSection(1);edit("style",2);}});
  label("赛道暴躁 / 火力全开",932,318,300,28,22,WHITE);label("延迟升挡  连续补油",932,355,280,52,19,MUTED);
  button("返回更多设置",24,610,1317,56,1,new Runnable(){public void run(){showSection(1);}});

  buildSection=-1;
  notice=label("",30,651,970,36,20,MUTED);
  view.setChildren(children.toArray(new WidgetModel[0]));showSection(0);
 }
 private void openOptions(int n){returnSection=section;showSection(n);}
 private boolean isSlider(int a,int b){int xx=a*1365/width,yy=b*700/height;return section==0?xx>=695&&xx<=1195&&yy>=302&&yy<=362:section==1&&xx>=330&&xx<=1166&&yy>=432&&yy<=478;}
 private void slide(int a){int xx=a*1365/width;if(section==0)edit("gain",1+(int)Math.round(69*Math.max(0,Math.min(1,(xx-695)/500.0))));else if(section==1)edit("gain",1+(int)Math.round(69*Math.max(0,Math.min(1,(xx-330)/836.0))));}
 private void swipe(int direction){if(!active||!parked())return;if(section<=1)showSection(direction>0?1:0);} 
 private void showSection(int n){section=n;for(WidgetModel w:main)w.set_visible(n==0);for(WidgetModel w:more)w.set_visible(n==1);for(WidgetModel w:engineOptions)w.set_visible(n==2);for(WidgetModel w:timeOptions)w.set_visible(n==3);for(WidgetModel w:modeOptions)w.set_visible(n==4);view.invalidate();}
 private void add(WidgetModel w){children.add(w);if(buildSection==0)main.add(w);if(buildSection==1)more.add(w);if(buildSection==2)engineOptions.add(w);if(buildSection==3)timeOptions.add(w);if(buildSection==4)modeOptions.add(w);} 
 public View widget(){return view;}
 public void shown(){if(closed||active)throw new IllegalStateException("Page already used");active=true;worker.scheduleWithFixedDelay(new Runnable(){public void run(){poll();}},0,350,TimeUnit.MILLISECONDS);} 
 @Override public void close(){active=false;closed=true;worker.shutdownNow();}
 private int x(int n){return n*width/1365;}private int y(int n){return n*height/700;}private int fs(int n){return Math.max(15,Math.min(x(n),y(n)));}
 private void box(int a,int b,int c,int d,int type){boxes.add(new int[]{a,b,c,d,type,buildSection});}
 private TextArea label(String s,int a,int b,int w,int h,int size,Color4b color){TextAreaParams p=new TextAreaParams();p.x=x(a);p.y=y(b);p.width=x(w);p.height=y(h);p.text=s;p.font=LabelFont.forText(new FontAttribs(WidgetParams.DEFAULT_FONT_ATTRIBS),s,fs(size));p.alignmentVertical=1;p.colorBackground=WidgetParams.DEFAULT_COLOR_BLACK_TRANSPARENT;TextArea l=new TextArea();int id=0x5e7d0000+ ++seq;l.init(p,"NSport.HostLabel."+id,id);l.set_colorForeground(new Color(color));l.setUI(new TextAreaUI());add(l);return l;}
 private TextArea button(String s,int a,int b,int w,int h,int type,Runnable action){box(a,b,w,h,type);Color4b tc=type==2?BLACKGREEN:type==3?REDTEXT:WHITE;TextArea l=label(s,a+24,b,w-36,h,28,tc);hit(a,b,w,h,action);return l;}
 private void hit(int a,int b,int w,int h,final Runnable action){ButtonParams p=new ButtonParams();p.x=x(a);p.y=y(b);p.width=x(w);p.height=y(h);p.interactive=true;p.buttonMode=0;p.eventSender="NSportHostPage";p.colorsBackground=new Color[10];Arrays.fill(p.colorsBackground,WidgetParams.DEFAULT_COLOR_BLACK_TRANSPARENT);Button v=new Button();int id=0x5e7d0000+ ++seq;v.init(p,"NSport.HostButton."+id,id);v.setUI(new ButtonUI());DefaultPushButtonController c=new DefaultPushButtonController();v.setController(c);c.addOutEventListener(new OutEventAdapter(){@Override public void outHMIEventFired(String e){if("released".equals(e)&&active)host.post(new Runnable(){public void run(){if(active)action.run();}});}});add(v);} 
 private boolean parked(){return snapshot!=null&&snapshot.parked&&System.nanoTime()-sampled<1000000000L;}
 private void edit(String k,int v){if(!parked()||snapshot.playing||!model.loaded||busy||model.conflict){note="驻车且停止声浪后才可调节";render();return;}model.set(k,v);render();save();}
 private void stepBoost(int delta){if(!model.loaded)return;int v=model.val("boost")+delta;if(v<-50)v=-50;if(v>50)v=50;edit("boost",v);} 
 private void save(){if(!parked()||snapshot.playing||!model.dirty()||model.conflict||busy){note="无可保存修改，或请驻车重新读取";render();return;}final Map<String,Object> m=model.changes();final Object revision=model.revision;submit(new Work(){public void run() throws Exception{client.saveDraft(m,revision);}},true);} 
 private boolean fresh(){return snapshot!=null&&System.nanoTime()-sampled<1000000000L;}
 private boolean stopAction(){return fresh()&&(snapshot.playing||StudioClient.requested(snapshot));}
 private void toggle(){if(busy)return;if(!fresh()){note="后台连接中";render();return;}
  if(stopAction()){submit(()->client.stop(),true);return;}
  arm(false);
 }
 private void arm(final boolean preview){
  if(busy)return;
  if(!fresh()||!model.loaded){note="后台连接中";render();return;}
  if(model.dirty()||model.conflict){note="配置待同步";render();return;}
  String reason=StudioClient.startBlock(snapshot);if(!reason.isEmpty()){note=reason;render();return;}
  final Object revision=snapshot.revision;
  submit(()->client.startAtSafeGain(preview,revision),true);
 }
 interface Work{void run()throws Exception;}
 private void submit(final Work task,final boolean resetDraft){if(!active||busy)return;busy=true;note="处理中";render();try{worker.execute(()->{String result;boolean ok=false;StudioClient.Snapshot next=null;try{if(!active)return;task.run();ok=true;result="请求已提交";}catch(Exception e){result=e instanceof java.io.IOException&&e.getMessage()!=null&&e.getMessage().matches("[\\p{IsHan} 0-9，]+")?e.getMessage():"操作未确认";}try{next=client.read();}catch(Exception ignored){}final String msg=result;final boolean reload=ok&&resetDraft;final StudioClient.Snapshot n=next;final long at=System.nanoTime();host.post(()->{if(active){snapshot=n;sampled=at;busy=false;if(reload)model.loaded=false;if(n!=null){try{model.observe(n.values,n.revision);}catch(RuntimeException e){model.loaded=false;}}note=msg;render();}});});}catch(RejectedExecutionException e){busy=false;}}
 private void poll(){if(!active||!pending.compareAndSet(false,true))return;StudioClient.Snapshot s=null;try{s=client.read();}catch(Exception ignored){}final StudioClient.Snapshot r=s;final long at=System.nanoTime();try{host.post(new Runnable(){public void run(){try{if(active){snapshot=r;sampled=at;if(r!=null&&!busy){try{model.observe(r.values,r.revision);}catch(RuntimeException e){model.loaded=false;note="配置不兼容";}}render();}}finally{pending.set(false);}}});}catch(RuntimeException e){pending.set(false);}}
 private void render(){boolean ok=model.loaded;int preset=ok?model.val("preset"):4, style=ok?model.val("style"):1;int gainValue=ok?model.val("gain"):0, boostValue=ok?model.val("boost"):0, t=ok?model.val("duration"):180;
  engine.set_text(ok?ENGINES[preset]:"--");modeDesc.set_text(ok?MODE_TEXT[style]:"--");modeDesc.set_colorForeground(new Color(scene.modeColor()));
  int rpm=displayRPM();rpmInfo.set_text(rpm<0?"--":Integer.toString(rpm));
  boolean fresh=fresh();health.set_text(fresh?"在线":"离线");
  String play=!fresh?"连接中":snapshot.playing?phaseText(snapshot.ignitionPhase):StudioClient.requested(snapshot)?"请求未结束":"声浪待机";
  if(fresh&&"error".equals(snapshot.state))play="播放未成功";
  request.set_text(play);gearLabel.set_text(fresh&&snapshot.valid&&snapshot.playing?"G "+snapshot.gear:"G --");
  homeGain.set_text(ok?gainValue+"%":"--");homeEnginePick.set_text(ok?ENGINES[preset]+"  >":"--");homeTimePick.set_text(!ok?"--":(t==0?"直到手动关闭":t+" 秒")+"  >");
  enginePick.set_text(ok?ENGINES[preset]+"  >":"--");durationPick.set_text(!ok?"--":(t==0?"直到手动关闭":t+" 秒")+"  >");boost.set_text(ok?((boostValue>0?"+":"")+boostValue+"%"):"--");gainReadout.set_text(ok?gainValue+"%":"--");
  boolean stopping=stopAction();int safe=fresh?StudioClient.safeGain(snapshot.values):-1;
  startButton.set_text(busy?"处理中":stopping?"熄火":"启动");
  buttonCaption.set_text(stopping?"ENGINE STOP":safe>0&&safe<gainValue?"启动音量 "+safe+"%":"ENGINE START");
  startButton.set_colorForeground(new Color(WHITE));
  save.set_text(busy?"提交中":model.dirty()?"保存设置":"设置已保存");
  String detail=note;if(fresh&&"error".equals(snapshot.state)){String m=snapshot.message;if(m.contains("PCM"))detail="声卡占用或不可用";else if(m.contains("stationary"))detail="车速条件未满足";else detail="播放失败，检查后台状态";}notice.set_text(model.conflict?"配置已变化，请重新读取":detail);
  view.invalidate();
 }
 private int displayRPM(){if(snapshot==null||!snapshot.valid||System.nanoTime()-sampled>=1000000000L)return -1;if(!snapshot.playing)return 0;return Double.isFinite(snapshot.synthRPM)?(int)Math.round(snapshot.synthRPM):-1;}
 private String phaseText(String p){switch(p){case "prime":return "机械预响";case "crank":return "起动机运转";case "catch":return "断续点火";case "flare":return "点火咆哮";case "settle":return "转速回落";case "shutdown":return "熄火余振";case "running":return "声浪运行中";default:return "等待音频状态";}}
 private final class Scene extends ViewUI{private RectangleDrawable unit;
  @Override protected void paintContent(Graphics3D g,ViewModel v,ContainerModel c,Rectangle dirty,Rectangle bounds,boolean clipping,float alpha,int effects){try{if(unit==null){unit=g.getDrawableManager().createRectangleDrawable();unit.set(0,0,1,1);}unit.setAlpha(alpha);rect(g,0,0,width,height,DARK);
   rounded(g,28,26,54,54,14,new Color4b(12,18,22)); // brand tile
   for(int i=0;i<30;i+=2){int lean=(30-i)/4;rect(g,x(38+lean),y(38+i),x(7),y(2),MINT);rect(g,x(62+lean),y(38+i),x(7),y(2),MINT);rect(g,x(42+lean+i*20/30),y(38+i),x(7),y(2),MINT);}
   rect(g,x(1018),y(55),x(12),y(12),snapshot!=null&&System.nanoTime()-sampled<1000000000L?MINT:MUTED);

   for(int[] r:boxes){if(r[5]!=-1&&r[5]!=section)continue;rounded(g,r[0],r[1],r[2],r[3],r[4]==0?16:12,boxColor(r[4]));}
   if(section==0){
    // Three static mode motifs. No extra timers, no fabricated telemetry.
    Color4b accent=modeColor();int mode=model.loaded?model.val("style"):1;
    if(mode==0){ // Comfort: twin low-amplitude flowing lines.
      for(int i=0;i<45;i++){int xx=64+i*7;int yy=310+(int)Math.round(18*Math.sin(i*Math.PI/22));rect(g,x(xx),y(yy),x(8),y(5),accent);rect(g,x(xx),y(yy+15),x(8),y(3),new Color4b(65,111,110));}
    }else if(mode==1){ // Sport: the original green sound-wave bars.
      for(int i=0;i<15;i++){int h=12+(7-Math.abs(7-i))*10;rect(g,x(68+i*23),y(317-h/2),x(7),y(h),accent);}
    }else{ // Race: accelerating rev bars and a small chequered flag motif.
      for(int i=0;i<12;i++){int h=14+i*6;rect(g,x(62+i*21),y(354-h),x(12),y(h),i>=9?new Color4b(255,111,95):new Color4b(155,78,70));}
      for(int r=0;r<3;r++)for(int col=0;col<4;col++)if((r+col)%2==0)rect(g,x(332+col*12),y(280+r*12),x(12),y(12),accent);
    }
    rect(g,x(56),y(380),x(354),y(2),new Color4b(65,76,75));
    track(g,695,329,500,model.loaded?(model.val("gain")-1)/69.0:0);
   } else if(section==1){track(g,330,452,836,model.loaded?(model.val("gain")-1)/69.0:0);}
   else if(section==4){ // distinct mode motifs, restrained native draw calls
    for(int j=0;j<3;j++){int left=88+j*422;Color4b col=j==0?new Color4b(131,205,195):j==1?MINT:new Color4b(255,111,95);for(int i=0;i<13;i++){int h=j==0?7+(int)(5*Math.sin(i*.5)):j==1?8+i*2:10+(i%3)*13;rect(g,x(left+i*23),y(430-h),x(13),y(h),col);}}
   }
  }catch(DrawableException e){logDrawableError(e);}super.paintContent(g,v,c,dirty,bounds,clipping,alpha,effects);} 
  private Color4b modeColor(){int m=model.loaded?model.val("style"):1;return m==0?new Color4b(131,205,195):m==2?new Color4b(255,111,95):MINT;}
  private Color4b boxColor(int k){if(k==0)return PANEL;if(k==1)return PANEL2;if(k==2)return MINT;if(k==3)return RED;if(k==5)return stopAction()?new Color4b(94,44,43):new Color4b(35,100,58); if(k>=10&&k<13)return selected(k)?new Color4b(35,113,75):PANEL2; if(k>=40&&k<43&&selected(k))return k==40?new Color4b(41,100,97):k==42?new Color4b(139,52,48):new Color4b(35,113,75); if(k>=40&&k<43)return k==40?new Color4b(27,54,56):k==42?new Color4b(65,38,38):new Color4b(31,59,42); if(selected(k))return new Color4b(35,113,75); return new Color4b(47,55,59);} 
  private boolean selected(int k){return model.loaded&&((k>=10&&k<13&&model.val("style")==k-10)||(k>=20&&k<25&&model.val("preset")==k-20)||(k>=30&&k<35&&model.val("duration")==PanelState.TIMES[k-30])||(k>=40&&k<43&&model.val("style")==k-40));}
  private void rounded(Graphics3D g,int a,int b,int w,int h,int r,Color4b color)throws DrawableException{rect(g,x(a),y(b+r),x(w),y(h-2*r),color);for(int i=0;i<r;i+=2){int d=(int)Math.round(r-Math.sqrt(r*r-(r-i)*(r-i)));int n=Math.min(2,r-i);rect(g,x(a+d),y(b+i),x(w-2*d),Math.max(1,y(n)),color);rect(g,x(a+d),y(b+h-i-n),x(w-2*d),Math.max(1,y(n)),color);}}
  private void track(Graphics3D g,int a,int b,int w,double f)throws DrawableException{rect(g,x(a),y(b),x(w),y(8),new Color4b(76,91,93));rect(g,x(a),y(b),x((int)(w*f)),y(8),MINT);rect(g,x(a+(int)(w*f)-4),y(b-5),x(8),y(18),MINT);} 
  private void rect(Graphics3D g,int a,int b,int w,int h,Color4b c)throws DrawableException{if(w<=0||h<=0)return;g.pushMatrix(Graphics3D.Matrix.VIEW);try{g.translateMatrix(Graphics3D.Matrix.VIEW,a,b,0);g.scaleMatrix(Graphics3D.Matrix.VIEW,w,h,1);unit.setColor(c);unit.draw();}finally{g.popMatrix(Graphics3D.Matrix.VIEW);}}
  @Override public void deInit(){if(unit!=null){unit.dispose();unit=null;}super.deInit();}}
}
