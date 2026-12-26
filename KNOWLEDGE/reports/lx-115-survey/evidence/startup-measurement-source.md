# 轻型启动测试源

隔离副本使用的测量脚本，和报告中的启动数字配套。

## startup_survey_test.go

~~~go
package box_test

import (
    "context"
    "encoding/json"
    "fmt"
    "runtime"
    "testing"
    "time"

    box "github.com/sagernet/sing-box"
    "github.com/sagernet/sing-box/include"
    "github.com/sagernet/sing-box/option"
    singjson "github.com/sagernet/sing/common/json"
)

func TestSurveyStartupScale(t *testing.T) {
    for _, count:=range []int{1, 100, 1000} {
        nodes:=make([]map[string]any,0,count+1)
        tags:=make([]string,0,count)
        for i:=0;i<count;i++ {
            tag:=fmt.Sprintf("direct-%d",i)
            tags=append(tags,tag)
            nodes=append(nodes,map[string]any{"type":"direct","tag":tag})
        }
        nodes=append(nodes,map[string]any{"type":"selector","tag":"selected","outbounds":tags})
        config,err:=json.Marshal(map[string]any{"log":map[string]any{"disabled":true},"outbounds":nodes,"route":map[string]any{"final":"selected"}})
        if err!=nil {t.Fatal(err)}
        for round:=0;round<5;round++ {
            ctx:=include.Context(context.Background())
            runtime.GC()
            var prev,live,final runtime.MemStats
            runtime.ReadMemStats(&prev)
            g0:=runtime.NumGoroutine()
            start:=time.Now()
            options,err:=singjson.UnmarshalExtendedContext[option.Options](ctx,config)
            if err!=nil {t.Fatal(err)}
            decoded:=time.Now()
            instance,err:=box.New(box.Options{Context:ctx,Options:options})
            if err!=nil {t.Fatal(err)}
            constructed:=time.Now()
            if err:=instance.Start();err!=nil {instance.Close();t.Fatal(err)}
            started:=time.Now()
            runtime.ReadMemStats(&live)
            g1:=runtime.NumGoroutine()
            if err:=instance.Close();err!=nil {t.Fatal(err)}
            closed:=time.Now()
            instance=nil
            options=option.Options{}
            ctx=nil
            runtime.GC()
            runtime.ReadMemStats(&final)
            t.Logf("n=%d round=%d decode=%s new=%s start=%s close=%s totalAlloc=%d startedHeapDelta=%d afterGCHeapDelta=%d startedGoroutinesDelta=%d closedGoroutinesDelta=%d",count,round,decoded.Sub(start),constructed.Sub(decoded),started.Sub(constructed),closed.Sub(started),live.TotalAlloc-prev.TotalAlloc,int64(live.HeapAlloc)-int64(prev.HeapAlloc),int64(final.HeapAlloc)-int64(prev.HeapAlloc),g1-g0,runtime.NumGoroutine()-g0)
        }
    }
}
~~~

## startup_retention_test.go

~~~go
package box_test

import (
    "context"
    "encoding/json"
    "fmt"
    "runtime"
    "testing"
    "time"

    box "github.com/sagernet/sing-box"
    "github.com/sagernet/sing-box/include"
    "github.com/sagernet/sing-box/option"
    singjson "github.com/sagernet/sing/common/json"
)

func surveyBuildAndClose(t *testing.T, config []byte) {
    t.Helper()
    ctx:=include.Context(context.Background())
    options,err:=singjson.UnmarshalExtendedContext[option.Options](ctx,config)
    if err!=nil {t.Fatal(err)}
    instance,err:=box.New(box.Options{Context:ctx,Options:options})
    if err!=nil {t.Fatal(err)}
    if err:=instance.Start();err!=nil {instance.Close();t.Fatal(err)}
    if err:=instance.Close();err!=nil {t.Fatal(err)}
}

func TestSurveyStartupRetention(t *testing.T) {
    nodes:=make([]map[string]any,0,1001)
    tags:=make([]string,0,1000)
    for i:=0;i<1000;i++ {
        tag:=fmt.Sprintf("direct-%d",i)
        tags=append(tags,tag)
        nodes=append(nodes,map[string]any{"type":"direct","tag":tag})
    }
    nodes=append(nodes,map[string]any{"type":"selector","tag":"selected","outbounds":tags})
    config,err:=json.Marshal(map[string]any{"log":map[string]any{"disabled":true},"outbounds":nodes,"route":map[string]any{"final":"selected"}})
    if err!=nil {t.Fatal(err)}
    nodes=nil
    tags=nil
    runtime.GC()
    var base,prev,now runtime.MemStats
    runtime.ReadMemStats(&base)
    prev=base
    for round:=0;round<8;round++ {
        surveyBuildAndClose(t,config)
        time.Sleep(100*time.Millisecond)
        runtime.GC()
        runtime.GC()
        runtime.ReadMemStats(&now)
        t.Logf("round=%d heap=%d deltaFromBase=%d deltaFromPrevious=%d objects=%d goroutines=%d",round,now.HeapAlloc,int64(now.HeapAlloc)-int64(base.HeapAlloc),int64(now.HeapAlloc)-int64(prev.HeapAlloc),now.HeapObjects,runtime.NumGoroutine())
        prev=now
    }
}
~~~
