package bench.hmidemo;

public final class LauncherProfileTest {
    public static void main(String[] args) {
        String a="/vw/hmi/jar/MIBHMI-STD-H48.6223.14-bin.jar";
        String b="/vw/hmi/jar/MIBHMI-STD-HCN1.1.134-bin.jar";
        String c="/vw/hmi/jar/MIBHMI-STD-HCN1.1.153-bin.jar";
        for(String expected:new String[]{a,b,c}) {
            require(Launcher.matchesBootClasspath(new String[]{"java","-Xbootclasspath/a:/other.jar:"+expected+":/osgi.jar"},expected),"exact active profile");
            require(!Launcher.matchesBootClasspath(new String[]{"java",expected},expected),"plain argument is not boot classpath");
        }
        require(!Launcher.matchesBootClasspath(new String[]{"-Xbootclasspath/a:"+b+":"+c},b),"ambiguous HMI entries");
        require(!Launcher.matchesBootClasspath(new String[]{"-Xbootclasspath/a:"+b},a),"wrong profile");
        require(!Launcher.matchesBootClasspath(new String[]{"-Xbootclasspath/a:"+b+".backup"},b),"suffix match rejected");
        System.out.println("PASS exact JVM boot profile, missing, wrong and ambiguous HMI paths");
    }
    private static void require(boolean value,String label){if(!value)throw new AssertionError(label);}
}
