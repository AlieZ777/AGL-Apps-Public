// SPDX-License-Identifier: GPL-3.0-only
package bench.hmidemo;
import java.util.*;
/** Pure draft state, independent of OEM classes. Only changed keys are written. */
final class PanelState {
 static final String[] KEYS={"preset","style","gain","boost","duration"};
 static final int[] TIMES={90,180,300,600,0};
 final Map<String,Object> base=new LinkedHashMap<>(),draft=new LinkedHashMap<>();
 Object revision; boolean loaded,conflict;
 static boolean allowed(String k,int v){switch(k){case "preset":return v>=0&&v<=4;case "style":return v>=0&&v<=2;case "gain":return v>=1&&v<=70;case "boost":return v>=-50&&v<=50;case "duration":for(int t:TIMES)if(t==v)return true;default:return false;}}
 void load(Map<String,Object> values,Object rev){for(String k:KEYS){int v=StudioClient.integer(values,k,Integer.MIN_VALUE);if(!allowed(k,v)||StudioClient.num(values.get(k))!=v)throw new IllegalArgumentException("Invalid "+k);}base.clear();for(String k:KEYS)base.put(k,StudioClient.integer(values,k,0));draft.clear();draft.putAll(base);revision=rev;loaded=true;conflict=false;}
 void observe(Map<String,Object> values,Object rev){if(!loaded||!dirty())load(values,rev);else if(!Objects.equals(revision,rev))conflict=true;}
 boolean dirty(){return !base.equals(draft);} int val(String key){return StudioClient.integer(draft,key,0);}
 void set(String k,int v){if(!loaded||!allowed(k,v))throw new IllegalArgumentException("Invalid "+k);draft.put(k,v);}
 Map<String,Object> changes(){Map<String,Object> m=new LinkedHashMap<>();for(String k:KEYS)if(!Objects.equals(base.get(k),draft.get(k)))m.put(k,draft.get(k));return m;}
 int nextDuration(){for(int i=0;i<TIMES.length;i++)if(TIMES[i]==val("duration"))return TIMES[(i+1)%TIMES.length];return 180;}
}
