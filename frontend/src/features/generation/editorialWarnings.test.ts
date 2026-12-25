import {it,expect} from "vitest";
import {editorialWarnings} from "./editorialWarnings";
import type {Group} from "./useContentReview";

it("flags repeated wording and missing units without changing the draft",()=>{
 const item={label:"Tỷ lệ 15",description:"",origin:"source" as const,quote:"Tỷ lệ 15%"};
 const group:Group={heading:"Tỷ lệ",visual:"",kind:"list",items:[item,{...item,quote:"",description:item.label},{...item,excluded:true}]};
 expect(editorialWarnings(group,true)).toHaveLength(2);
 expect(item.label).toBe("Tỷ lệ 15");
 expect(editorialWarnings({...group,excluded:true},true)).toEqual([]);
 expect(editorialWarnings({...group,items:[{...item,label:"Tỷ lệ 15%"}]},true)).toEqual([]);
 expect(editorialWarnings({...group,items:[{...item,label:"Kiểm thử",description:"Kiểm thử."}]},false)).toHaveLength(1);
});
